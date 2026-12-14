import Foundation

@main struct StatementCheck {
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(
      UUID().uuidString + ".csv")
    defer { try? FileManager.default.removeItem(at: url) }
    try Data(repeating: 65, count: Statement.limit + 1).write(to: url)
    do {
      _ = try await Statement.read(url)
      preconditionFailure()
    } catch is API.Issue {}
    try Data([255]).write(to: url)
    do {
      _ = try await Statement.read(url)
      preconditionFailure()
    } catch is API.Issue {}
    try Data(Statement.example.utf8).write(to: url)
    let csv = try await Statement.read(url)
    precondition(csv == Statement.example)
    do {
      _ = try await Statement.parse(initial.Version, "bad")
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.localizedDescription.contains("1行目")) }
    let file = try await Statement.parse(initial.Version, csv)
    precondition(file.Rows.map(\.Status) == ["new", "new", "review"] && !file.available(2))
    do {
      _ = try await file.preview([2], distinct: [2])
      preconditionFailure()
    } catch is API.Issue {}
    let trial = try await file.preview([0], distinct: [])
    try await FactInput.discard(trial)
    let unchanged = try await Cash.load()
    precondition(unchanged.Version == initial.Version)
    let r = try await file.preview([0, 1], distinct: [])
    let token = FactInput.Token(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString)
    let saved = try await FactInput.confirm(token)
    let retry = try await FactInput.confirm(token)
    precondition(saved.Count == 2 && saved.Version == retry.Version)
    let again = try await Statement.parse(saved.Version, csv)
    precondition(again.Rows.map(\.Status) == ["registered", "registered", "review"])
    let more =
      csv.replacingOccurrences(of: "-3210", with: "-3220")
      + "\nbank,見本銀行,three,2032-04-16,5600,別返金,confirmed,false\nbank,見本銀行,four,2032-04-25,-200,雑費,confirmed,false"
    let overlap = try await Statement.parse(saved.Version, more)
    precondition(
      overlap.Rows.map(\.Status) == ["registered", "updated", "review", "review", "new"])
    do {
      _ = try await overlap.preview([3], distinct: [])
      preconditionFailure()
    } catch is API.Issue {}
    let different = try await overlap.preview([3], distinct: [3])
    precondition(!different.ID.isEmpty)
    try await FactInput.discard(different)
    let revised = try await overlap.preview([1, 4], distinct: [])
    let updated = try await FactInput.confirm(
      .init(ID: revised.ID, Version: revised.Version, OperationID: UUID().uuidString))
    let after = try await Cash.load()
    precondition(
      updated.Count == 2
        && after.Planned.Days.last!.Closing == initial.Planned.Days.last!.Closing + 5600 - 3220
          - 200
    )
    do {
      _ = try await Statement.parse(saved.Version, csv)
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.conflict) }
    struct Bill: Encodable {
      let Card = "見本"
      let Payment = "2032-05-07"
      let Amount = 4721
      let Confirmed = true
    }
    struct Schedule: Encodable {
      let Version: String
      let Bills: [Bill]
    }
    struct Preview: Decodable { let ID, Version: String }
    let bill: Preview = try await API.request(
      "facts/schedule",
      body: JSONEncoder().encode(Schedule(Version: updated.Version, Bills: [Bill()])))
    let billed = try await FactInput.confirm(
      .init(ID: bill.ID, Version: bill.Version, OperationID: UUID().uuidString))
    let linked = try await Statement.parse(
      billed.Version, csv + "\nbank,見本銀行,five,2032-05-07,-4721,見本引落,confirmed,false")
    let match = try await linked.preview([3], distinct: [])
    precondition(match.ID.isEmpty && match.Pairs?.count == 1)
    let pair = match.Pairs![0]
    precondition(pair.CanLink)
    for choice in ["same", "distinct"] {
      let result = try await linked.preview([3], distinct: [], decisions: [pair.decision(choice)])
      let delta =
        result.After.Forecast.Days!.last!.Closing - result.Before.Forecast.Days!.last!.Closing
      precondition(!result.ID.isEmpty && delta == (choice == "same" ? 0 : -4721))
      try await FactInput.discard(result)
    }
    print("CSV checks passed")
  }
}
