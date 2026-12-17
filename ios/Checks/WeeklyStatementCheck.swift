import Foundation

@main struct WeeklyStatementCheck {
  static func main() async throws {
    let args = CommandLine.arguments
    guard args.count == 4, args[1] == "--demo" else { throw API.Issue("架空の停止結果と取得結果を指定してください。") }
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    let stopped = try await WeeklyStatement.open(
      URL(fileURLWithPath: args[2]), version: initial.Version)
    precondition(stopped.Report.Outcome == "locked" && stopped.Batch == nil)
    let url = URL(fileURLWithPath: args[3])
    let file = try await WeeklyStatement.open(url, version: initial.Version)
    precondition(file.Report.serviceName == "三井住友銀行")
    precondition(!file.Report.startedInJapan.contains("T"))
    precondition(stopped.Report.savedInJapan == nil)
    precondition(file.Report.savedInJapan?.contains("T") == false)
    precondition(!file.Report.finishedInJapan.contains("T"))
    guard let batch = file.Batch else { preconditionFailure() }
    precondition(batch.Rows.count == 1 && batch.Income == 97 && batch.Expense == 0)
    precondition(batch.available(0) && !batch.Rows[0].Candidate.Select)
    let scratch = FileManager.default.temporaryDirectory.appendingPathComponent(
      UUID().uuidString + ".statement")
    defer { try? FileManager.default.removeItem(at: scratch) }
    let original = try JSONDecoder().decode(
      WeeklyStatement.Payload.self, from: Data(contentsOf: url))
    let changed = WeeklyStatement.Payload(Report: original.Report, CSV: original.CSV + " ")
    try JSONEncoder().encode(changed).write(to: scratch)
    do {
      _ = try await WeeklyStatement.open(scratch, version: initial.Version)
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.localizedDescription.contains("保存日時")) }
    try Data(repeating: 65, count: 512 * 1024 + 1).write(to: scratch)
    do {
      _ = try await WeeklyStatement.open(scratch, version: initial.Version)
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.localizedDescription.contains("512")) }
    let trial = try await batch.preview([0], distinct: [])
    try await FactInput.discard(trial)
    let unchanged = try await Cash.load()
    precondition(unchanged.Version == initial.Version)
    let review = try await batch.preview([0], distinct: [])
    let token = FactInput.Token(
      ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
    let saved = try await FactInput.confirm(token)
    let retry = try await FactInput.confirm(token)
    precondition(saved.Count == 1 && retry.Version == saved.Version)
    let duplicate = try await WeeklyStatement.open(url, version: saved.Version)
    precondition(
      duplicate.Batch?.Rows.first?.Status == "registered" && duplicate.Batch?.available(0) == false)
    print("Weekly statement checks passed")
  }
}
