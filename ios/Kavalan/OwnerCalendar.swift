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
    var source: TaskOption?

    func activity() throws -> Activity {
      let name = title.trimmingCharacters(in: .whitespacesAndNewlines)
      guard !name.isEmpty, name.unicodeScalars.count <= 200 else {
        throw API.Issue("活動名を1〜200文字で入力してください。")
      }
      if priority == "high" {
        return try Activity(Title: name, Priority: priority, Due: source?.Due ?? "", Minutes: 0, Fixed: fixed.slot())
      }
      guard let n = Int(minutes.isEmpty ? "30" : minutes), (1...1440).contains(n) else {
        throw API.Issue("所要時間は1〜1440分で入力してください。")
      }
      return Activity(Title: name, Priority: priority, Due: deadline.map(stamp) ?? "", Minutes: n, Fixed: nil)
    }
  }

  struct TaskOption: Decodable {
    let ID, Title, Due: String

    func input() throws -> Input {
      let date = diaryDate(Due)
      guard !ID.isEmpty, !Title.isEmpty, Due.isEmpty || date != nil else {
        throw API.Issue("元のタスクを確認してください。")
      }
      return Input(title: Title, deadline: date, source: self)
    }
  }

  static func options() async throws -> [TaskOption] {
    try await API.request("day/task-options", body: Data("{}".utf8))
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
          $0.source == nil && $0.title.isEmpty && $0.priority == "medium" && $0.minutes == "30" && $0.deadline == nil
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
    let ID, Title, Priority, Reason, Due: String
    let When: Slot?
  }

  struct PreviewData: Decodable {
    struct PlanData: Decodable { let Decisions: [Decision] }
    struct ReviewData: Decodable {
      struct Removal: Decodable { let TaskID, Title: String }
      struct Addition: Decodable, Equatable { let ID, Title, Due: String }
      let Events: [Decision]
      let Create: [Addition]?
      let Delete: [Removal]?
    }
    let Date, Digest: String
    let Plan: PlanData
    let Review: ReviewData
    var additions: [ReviewData.Addition] { Review.Create ?? [] }
    var removals: [ReviewData.Removal] { Review.Delete ?? [] }
  }

  struct Draft: Decodable {
    let Key: String
    let Preview: PreviewData
    private enum CodingKeys: String, CodingKey { case Key, Preview }
    var links = [String: String]()
    var retained = [PreviewData.ReviewData.Addition]()
    var deletionIDs: [String] { Preview.removals.map(\.TaskID) }

    func checked() throws -> Self {
      guard !Key.isEmpty, !Preview.Digest.isEmpty,
        Preview.additions.sorted(by: { $0.ID < $1.ID }) == retained.sorted(by: { $0.ID < $1.ID }),
        Set(deletionIDs).count == deletionIDs.count,
        Preview.removals.allSatisfy({ !$0.TaskID.isEmpty && links[$0.Title] == $0.TaskID }),
        !Preview.Review.Events.isEmpty, Preview.Review.Events.allSatisfy({ $0.When != nil })
      else { throw API.Issue("登録対象が変わりました。予定案を作り直してください。") }
      return self
    }
  }

  struct Edit: Identifiable {
    let id, title, priority: String
    var keep: Bool?
    var selected: Bool
    var time: Interval

    init(_ decision: Decision) {
      id = decision.ID
      title = decision.Title
      priority = decision.Priority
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
      let Deletes: [String]?
      let NeedsLogin: Bool?

      func deletion(_ index: Int) -> String {
        guard let states = Deletes, states.indices.contains(index) else { return "削除保留" }
        switch states[index] {
        case "confirmed": return "削除確認済み"
        case "mismatch": return "登録先または内容が変わったため削除保留"
        case "unknown": return "削除結果が未確認"
        default: return "削除保留"
        }
      }
    }
    let Preview: PreviewData
    let Events: Report
    let Tasks: Report?
    let Missed: [String]?

    func missed(_ id: String) -> Bool { Missed?.contains(id) == true }

    var unknown: Bool {
      Events.Writes.contains { $0.Outcome == "unknown" }
        || Tasks?.Writes.contains { $0.Outcome == "unknown" } == true
    }

    var retry: Bool {
      if Tasks?.Writes.contains(where: { $0.Outcome != "confirmed" }) == true { return true }
      if Events.Writes.contains(where: { !["confirmed", "skipped"].contains($0.Outcome) }) { return true }
      return Preview.removals.indices.contains { i in
        guard let states = Events.Deletes, states.indices.contains(i) else { return true }
        return !["confirmed", "mismatch"].contains(states[i])
      }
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
    var links = [String: String]()
    for (input, activity) in zip(inputs, day.Activities) {
      guard let source = input.source else { continue }
      guard !source.ID.isEmpty, source.Title == activity.Title, source.Due == activity.Due,
        links[activity.Title] == nil else { throw API.Issue("元のタスクと件名・期限が一致しません。") }
      links[activity.Title] = source.ID
    }
    struct Proposal: Encodable { let Day: Day; let Links: [String: String] }
    let body = try JSONEncoder().encode(Proposal(Day: day, Links: links))
    var draft: Draft = try await API.request("day/preview", body: body)
    draft.links = links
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
    var retained = [PreviewData.ReviewData.Addition]()
    for item in draft.Preview.Plan.Decisions where item.Priority == "medium"
      && initial.contains(item.ID) && !selected.contains(item.ID) {
      if draft.links[item.Title] != nil {
        keep[item.ID] = false
        continue
      }
      guard let choice = edits.first(where: { $0.id == item.ID })?.keep else {
        throw API.Issue("「" + item.Title + "」を To Do に残すか選んでください。")
      }
      keep[item.ID] = choice
      if choice { retained.append(.init(ID: item.ID, Title: item.Title, Due: item.Due)) }
    }
    let revision = Revision(Key: draft.Key, Edits: placements, Keep: keep)
    var result: Draft = try await API.request("day/preview", body: JSONEncoder().encode(revision))
    guard result.Key == draft.Key else { throw API.Issue("予定案を作り直してください。") }
    result.links = draft.links
    result.retained = retained
    return try result.checked()
  }

  static func history() async throws -> History {
    try await API.request("day/history", body: Data("{}".utf8))
  }

  static func confirm(_ draft: Draft, approved: Set<String> = []) async throws -> History {
    _ = try draft.checked()
    guard Set(draft.deletionIDs) == approved else { throw API.Issue("削除するタスクを確認してください。") }
    return try await submit("confirm", key: draft.Key, digest: draft.Preview.Digest, deletions: draft.deletionIDs)
  }

  static func setMissed(key: String, record: Record, id: String, missed: Bool) async throws -> History {
    guard record.Preview.Review.Events.contains(where: { $0.ID == id }) else {
      throw API.Issue("確定した予定を選んでください。")
    }
    struct Update: Encodable { let Key, ID: String; let Missed: Bool }
    let body = try JSONEncoder().encode(Update(Key: key, ID: id, Missed: missed))
    let result: History = try await API.request("day/missed", body: body)
    guard let saved = result[key], saved.Preview.Digest == record.Preview.Digest,
      saved.Preview.Review.Events.contains(where: { $0.ID == id }), saved.missed(id) == missed
    else { throw API.Issue("未実施の記録を確認できません。履歴を更新してください。") }
    return result
  }

  static func check(key: String, record: Record) async throws -> History {
    guard record.unknown else { throw API.Issue("結果が不明な登録はありません。") }
    return try await submit("check", key: key, digest: record.Preview.Digest)
  }

  static func resume(key: String, record: Record) async throws -> History {
    guard record.retry else { throw API.Issue("再試行できる予定がありません。") }
    return try await submit("resume", key: key, digest: record.Preview.Digest)
  }

  private static func submit(_ action: String, key: String, digest: String, deletions: [String]? = nil) async throws -> History {
    struct Submission: Encodable { let Key, Digest: String; let DeleteIDs: [String]? }
    let body = try JSONEncoder().encode(Submission(Key: key, Digest: digest, DeleteIDs: deletions))
    let result: History = try await API.request("day/" + action, body: body)
    guard result[key]?.Preview.Digest == digest else { throw API.Issue("確定履歴を確認してください。") }
    return result
  }
}
