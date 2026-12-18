import Foundation

enum OwnerCalendar {
  typealias Slot = DayTrial.Slot

  struct Interval: Identifiable {
    let id = UUID()
    var start = ""
    var end = ""

    static func minutes(_ value: String) -> Int? {
      guard value.count == 4, value.allSatisfy({ $0.isASCII && $0.isNumber }),
        let h = Int(value.prefix(2)), let m = Int(value.suffix(2)), h < 24, m < 60
      else { return nil }
      return h * 60 + m
    }

    func slot() throws -> Slot {
      guard let a = Self.minutes(start), let b = end == "2400" ? 1440 : Self.minutes(end), a < b
      else { throw API.Issue("開始と終了を4桁で入力し、終了を開始より後にしてください。") }
      return Slot(Start: a, End: b)
    }
  }

  struct Input: Identifiable {
    let id = UUID()
    var title = ""
    var priority = "medium"
    var minutes = "30"
    var fixed = Interval()
    var deadline: Date?

    func activity() throws -> Activity {
      let name = title.trimmingCharacters(in: .whitespacesAndNewlines)
      guard !name.isEmpty, name.unicodeScalars.count <= 200 else {
        throw API.Issue("活動名を1〜200文字で入力してください。")
      }
      if priority == "high" {
        return try Activity(Title: name, Priority: priority, Due: "", Minutes: 0, Fixed: fixed.slot())
      }
      guard let n = Int(minutes.isEmpty ? "30" : minutes), (1...1440).contains(n) else {
        throw API.Issue("所要時間は1〜1440分で入力してください。")
      }
      return Activity(Title: name, Priority: priority, Due: deadline.map(stamp) ?? "", Minutes: n, Fixed: nil)
    }
  }

  struct Candidates {
    let slots: [Interval]
    let activities: [Input]

    func apply(free: inout [Interval], inputs: inout [Input]) {
      if !slots.isEmpty {
        free.removeAll { $0.start.isEmpty && $0.end.isEmpty }
        free.append(contentsOf: slots)
      }
      if !activities.isEmpty {
        inputs.removeAll {
          $0.title.isEmpty && $0.priority == "medium" && $0.minutes == "30" && $0.deadline == nil
            && $0.fixed.start.isEmpty && $0.fixed.end.isEmpty
        }
        inputs.append(contentsOf: activities)
      }
    }
  }

  static func candidates(_ text: String) async throws -> Candidates {
    struct Reply: Decodable {
      let Free: [Slot]?
      let Activities: [Activity]?
    }
    let result: Reply = try await API.request("day/lines", body: JSONEncoder().encode(["Text": text]))
    let invalid = API.Issue("空き時間と活動を1行ずつ入力してください。")
    let slots = try (result.Free ?? []).map { slot -> Interval in
      guard slot.Start >= 0, slot.Start < slot.End, slot.End <= 1440 else { throw invalid }
      return Interval(start: clock(slot.Start), end: clock(slot.End))
    }
    let activities = try (result.Activities ?? []).map { row -> Input in
      let due = diaryDate(row.Due)
      guard row.Fixed == nil, ["medium", "low"].contains(row.Priority),
        row.Due.isEmpty || due != nil, !row.Title.isEmpty, (0...1440).contains(row.Minutes)
      else { throw invalid }
      return Input(title: row.Title, priority: row.Priority,
                   minutes: row.Minutes == 0 ? "" : String(row.Minutes), deadline: due)
    }
    guard !slots.isEmpty || !activities.isEmpty else { throw invalid }
    return Candidates(slots: slots, activities: activities)
  }

  struct Activity: Codable {
    let Title, Priority, Due: String
    let Minutes: Int
    let Fixed: Slot?
  }

  struct Decision: Decodable {
    let ID, Title, Priority, Reason: String
    let When: Slot?
  }

  struct PreviewData: Decodable {
    struct PlanData: Decodable { let Decisions: [Decision] }
    struct ReviewData: Decodable {
      struct Change: Decodable {}
      let Events: [Decision]
      let Create, Delete: [Change]?
    }
    let Date, Digest: String
    let Plan: PlanData
    let Review: ReviewData
    var calendarOnly: Bool {
      (Review.Create ?? []).isEmpty && (Review.Delete ?? []).isEmpty
    }
  }

  struct Draft: Decodable {
    let Key: String
    let Preview: PreviewData
    func checked() throws -> Self {
      guard !Key.isEmpty, !Preview.Digest.isEmpty, Preview.calendarOnly,
        !Preview.Review.Events.isEmpty, Preview.Review.Events.allSatisfy({ $0.When != nil })
      else { throw API.Issue("登録対象が変わりました。予定案を作り直してください。") }
      return self
    }
  }

  struct Edit: Identifiable {
    let id, title: String
    var selected: Bool
    var time: Interval

    init(_ decision: Decision) {
      id = decision.ID
      title = decision.Title
      selected = decision.When != nil
      time = Interval()
      if let slot = decision.When {
        time.start = clock(slot.Start)
        time.end = clock(slot.End)
      }
    }
  }

  struct Record: Decodable {
    struct Report: Decodable {
      struct Write: Decodable {
        let Outcome: String
        var label: String {
          switch Outcome {
          case "confirmed": "登録確認済み"
          case "failed": "登録失敗"
          case "skipped": "開始時刻を過ぎたため未登録"
          case "unchecked": "未送信"
          default: "登録結果が未確認"
          }
        }
      }
      let Writes: [Write]
    }
    let Preview: PreviewData
    let Events: Report
    var retry: Bool {
      Preview.calendarOnly && Events.Writes.contains { !["confirmed", "skipped"].contains($0.Outcome) }
    }
  }
  typealias History = [String: Record]

  static func clock(_ n: Int) -> String { String(format: "%02d%02d", n / 60, n % 60) }

  static func available() async -> Bool {
    (try? await API.request("day/calendar-access", body: Data("{}".utf8)) as Bool) == true
  }

  static func propose(date: String, free: [Interval], inputs: [Input]) async throws -> Draft {
    struct Day: Encodable {
      let Date: String
      let Free: [Slot]
      let Activities: [Activity]
    }
    let day = try Day(Date: date, Free: free.map { try $0.slot() }.sorted { $0.Start < $1.Start },
                      Activities: inputs.map { try $0.activity() })
    let draft: Draft = try await API.request("day/preview", body: JSONEncoder().encode(["Day": day]))
    return try draft.checked()
  }

  static func adjust(_ draft: Draft, edits: [Edit], initial: Set<String>) async throws -> Draft {
    struct Placement: Encodable { let ID: String; let Start, End: Int }
    struct Revision: Encodable { let Key: String; let Edits: [Placement]; let Keep: [String: Bool] }
    let placements = try edits.filter(\.selected).map {
      let slot = try $0.time.slot()
      return Placement(ID: $0.id, Start: slot.Start, End: slot.End)
    }
    let selected = Set(placements.map(\.ID))
    var keep = [String: Bool]()
    for item in draft.Preview.Plan.Decisions where item.Priority == "medium"
      && initial.contains(item.ID) && !selected.contains(item.ID) {
      keep[item.ID] = false
    }
    let revision = Revision(Key: draft.Key, Edits: placements, Keep: keep)
    let result: Draft = try await API.request("day/preview", body: JSONEncoder().encode(revision))
    return try result.checked()
  }

  static func history() async throws -> History {
    try await API.request("day/history", body: Data("{}".utf8))
  }

  static func confirm(_ draft: Draft) async throws -> History {
    _ = try draft.checked()
    return try await submit("confirm", key: draft.Key, digest: draft.Preview.Digest)
  }

  static func resume(key: String, record: Record) async throws -> History {
    guard record.retry else { throw API.Issue("再試行できる予定がありません。") }
    return try await submit("resume", key: key, digest: record.Preview.Digest)
  }

  private static func submit(_ action: String, key: String, digest: String) async throws -> History {
    let body = try JSONEncoder().encode(["Key": key, "Digest": digest])
    let result: History = try await API.request("day/" + action, body: body)
    guard result[key]?.Preview.Digest == digest else { throw API.Issue("確定履歴を確認してください。") }
    return result
  }
}
