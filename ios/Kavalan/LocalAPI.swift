import Foundation

struct Day: Decodable {
  struct Photo: Decodable { let ID: String }
  let Date: String
  let Revision, Grams: Int
  let Photos: [Photo]
}

struct Change: Encodable {
  let OperationID = UUID().uuidString
  let Date, OriginalDate: String
  let Revision, Grams: Int
  let Photo: Data?
}

enum API {
  static let origin = "http://127.0.0.1:18471"
  static let endpoint = origin + "/v1/day"
  struct Issue: LocalizedError {
    let errorDescription: String?
    init(_ text: String) { errorDescription = text }
  }
  static func read(_ date: String) async throws -> Day {
    let (data, response) = try await URLSession.shared.data(
      from: URL(string: endpoint + "?date=" + date)!)
    guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw Issue("記録を読み込めませんでした。") }
    return try JSONDecoder().decode(Day.self, from: data)
  }
  static func save(_ change: Change) async throws {
    var req = URLRequest(url: URL(string: endpoint)!)
    req.httpMethod = "POST"
    req.setValue(origin, forHTTPHeaderField: "Origin")
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    req.httpBody = try JSONEncoder().encode(change)
    let (_, response) = try await URLSession.shared.data(for: req)
    switch (response as? HTTPURLResponse)?.statusCode {
    case 200: return
    case 409: throw Issue("記録が更新されたか、登録済みです。最新の記録を確認してください。")
    case 422: throw Issue("入力値または写真の形式を確認してください。")
    default: throw URLError(.badServerResponse)
    }
  }
}

func stamp(_ date: Date) -> String {
  let f = DateFormatter()
  f.locale = Locale(identifier: "en_US_POSIX")
  f.timeZone = .current
  f.dateFormat = "yyyy-MM-dd"
  return f.string(from: date)
}
