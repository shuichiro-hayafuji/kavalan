import Foundation

enum OwnerTask {
  enum Outcome: String, Codable {
    case confirmed, failed, unknown, unchecked

    var label: String {
      switch self {
      case .confirmed: "登録確認済み"
      case .failed: "登録失敗"
      case .unknown: "登録結果が未確認"
      case .unchecked: "送信待ち"
      }
    }
  }

  struct Receipt: Codable {
    let Key, Title, Due: String
    let Outcome: OwnerTask.Outcome
  }

  struct Request: Encodable {
    struct Input: Encodable {
      let Title, Due: String
      let ReceiptOnly = true
    }
    let Key = UUID().uuidString
    let Task: Input

    init?(title: String, deadline: Date?) {
      let value = title.trimmingCharacters(in: .whitespacesAndNewlines)
      guard !value.isEmpty, value.unicodeScalars.count <= 200,
        value.rangeOfCharacter(from: .controlCharacters) == nil else { return nil }
      Task = Input(Title: value, Due: deadline.map(stamp) ?? "")
    }
  }

  struct Candidate {
    let title: String
    let deadline: Date?
  }

  static func candidate(_ text: String) async throws -> Candidate {
    struct Reply: Decodable { let Intent, Title, Due: String }
    let row: Reply = try await API.request("day/task-line", body: JSONEncoder().encode(["Text": text]))
    if row.Intent == "schedule" {
      throw API.Issue("時間を確保する場合は「予定を組む」を使ってください。")
    }
    let due = diaryDate(row.Due)
    guard row.Intent == "task", row.Due.isEmpty || due != nil,
      Request(title: row.Title, deadline: due) != nil
    else { throw API.Issue("件名を確認してください。期限を指定する場合は西暦を含めて入力してください。") }
    return Candidate(title: row.Title, deadline: due)
  }

  static func available() async -> Bool {
    (try? await API.request("day/task-access", body: Data("{}".utf8)) as Bool) == true
  }

  static func submit(_ request: Request) async -> Outcome {
    struct Result: Decodable { let Outcome: OwnerTask.Outcome }
    do {
      let result: Result = try await API.request("day/task", body: JSONEncoder().encode(request))
      return result.Outcome
    } catch {
      return .unknown
    }
  }

  static func history(check key: String? = nil, retry: Receipt? = nil) async throws -> [Receipt] {
    let rows: [Receipt]
    if let retry {
      guard key == nil, retry.Outcome == .failed || retry.Outcome == .unchecked else {
        throw API.Issue("再試行する前に履歴を確認してください。")
      }
      rows = try await API.request("day/task-retry", body: JSONEncoder().encode(retry))
      guard rows.contains(where: { $0.Key == retry.Key && $0.Title == retry.Title && $0.Due == retry.Due })
      else { throw API.Issue("再試行した依頼の履歴を確認できません。") }
    } else {
      let body = try JSONEncoder().encode(key.map { ["Key": $0] } ?? [:])
      rows = try await API.request("day/task-history", body: body)
    }
    guard Set(rows.map(\.Key)).count == rows.count,
      rows.allSatisfy({ !$0.Key.isEmpty && !$0.Title.isEmpty }),
      key == nil || rows.contains(where: { $0.Key == key })
    else { throw API.Issue("登録履歴を確認できませんでした。") }
    return rows
  }
}

struct DestinationInspection: Decodable {
  struct Row: Decodable {
    let Name, Read, Target, Permission: String
  }
  let Configured: Bool
  let Calendar, ToDo: Row

  static func load() async throws -> Self {
    try await API.request("day/destinations", body: Data("{}".utf8))
  }
}
