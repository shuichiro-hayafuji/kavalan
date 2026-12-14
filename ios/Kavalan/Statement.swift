import Foundation

struct Statement: Decodable {
  let Version: String
  let Rows: [FactInput.Row]
  let Lines: [Int]
  let Income, Expense, Unknown: Int
  static let statuses = ["new", "updated", "registered", "review"]
  static let labels = ["new": "新規", "updated": "更新", "registered": "登録済み", "review": "要確認"]
  static let example = """
    kind,source,id,date,yen,category,confidence,included
    bank,見本銀行,one,2032-04-16,5600,返金,confirmed,false
    card_payment,見本カード,two,2032-04-20,-3210,カード引落,estimated,false
    bank,見本銀行,,2032-04-22,-7600,IDなし,confirmed,false
    """
  static let limit = 256 * 1024
  static func read(_ url: URL) async throws -> String {
    guard url.isFileURL else { throw API.Issue("ファイルを選んでください。") }
    let scoped = url.startAccessingSecurityScopedResource()
    defer { if scoped { url.stopAccessingSecurityScopedResource() } }
    guard try url.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile == true else {
      throw API.Issue("通常のCSVファイルを選んでください。")
    }
    let handle = try FileHandle(forReadingFrom: url)
    defer { try? handle.close() }
    var data = Data()
    while let part = try handle.read(upToCount: limit + 1 - data.count), !part.isEmpty {
      data.append(part)
      guard data.count <= limit else { throw API.Issue("256 KiBを超えています。ファイルを分けてください。") }
    }
    guard let text = String(data: data, encoding: .utf8) else {
      throw API.Issue("UTF-8のCSVを指定してください。")
    }
    return text
  }
  static func parse(_ version: String, _ csv: String) async throws -> Statement {
    let result: Statement = try await API.request(
      "facts/csv", body: JSONEncoder().encode(["Version": version, "CSV": csv]))
    guard result.Rows.count == result.Lines.count, result.Version == version else {
      throw API.Issue("明細を読み直してください。")
    }
    return result
  }
  func available(_ index: Int) -> Bool {
    Rows[index].Status != "registered" && !Rows[index].Candidate.Fact.ID.isEmpty
  }
  func preview(_ selected: Set<Int>, distinct: Set<Int>, decisions: [FactInput.Decision] = [])
    async throws -> FactInput.Review
  {
    guard !selected.isEmpty else { throw API.Issue("反映する行を選んでください。") }
    let rows = try selected.sorted().map { index -> FactInput.Candidate in
      guard Rows.indices.contains(index), available(index) else {
        throw API.Issue("登録済み、または取引IDがありません。")
      }
      var row = Rows[index].Candidate
      row.Select = true
      row.Distinct = distinct.contains(index)
      if Rows[index].Status == "review" && !row.Distinct {
        throw API.Issue(String(Lines[index]) + "行目の重複を確認してください。")
      }
      return row
    }
    let body = try JSONEncoder().encode(
      FactInput.Intake(Version: Version, Rows: rows, Decisions: decisions))
    guard body.count <= 512 * 1024 else { throw API.Issue("選択した行が多すぎます。数回に分けてください。") }
    return try await API.request("facts/review", body: body)
  }
}
