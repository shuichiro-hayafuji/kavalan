import Foundation

@main struct RecurrenceCheck {
  static func save(_ review: Billing.Review) async throws -> Billing.Desk {
    precondition(!review.ID.isEmpty)
    let token = FactInput.Token(
      ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
    let committed = try await FactInput.confirm(token)
    let loaded: Billing.Desk = try await API.request("schedule")
    precondition(committed.Version == loaded.Version)
    return loaded
  }
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let desk: Billing.Desk = try await API.request("schedule")
    precondition(desk.Version == "demo")
    var draft = Billing.Recurrence(nil, start: "2032-03-31")
    draft.category = "見本返済"
    draft.amount = "-7601"
    draft.byMonth = ["1": "-43012", "7": "-43012", "4": "-7300"]
    draft.changes = [
      .init(month: "2032-04", amount: "-6800", payment: "2032-05-12"),
      .init(month: "2032-05", skip: true),
    ]
    let trial = try await draft.input(desk).preview()
    let lines = trial.Schedule.Lines!
    precondition(lines.map(\.Yen) == [-7601, -6800, -7601, -43012, -7601])
    precondition(
      lines.map(\.Payment) == [
        "2032-03-31", "2032-05-12", "2032-06-30", "2032-07-31", "2032-08-31",
      ])
    try await FactInput.discard(id: trial.ID)
    let stored = try await save(draft.input(desk).preview())
    let reloaded = Billing.Recurrence(stored.Rules![0], start: "")
    precondition(reloaded.byMonth == draft.byMonth && reloaded.changes.last?.skip == true)
    let unchanged = try await reloaded.input(stored).preview()
    precondition(unchanged.ID.isEmpty)
    do {
      _ = try draft.input(stored)
      preconditionFailure()
    } catch is API.Issue {}
    var card = Billing.Recurrence(nil, start: "2032-03-31")
    card.category = "見本定期券"
    card.card = "見本カード"
    card.every = 3
    card.amount = "8700"
    do {
      _ = try card.input(stored)
      preconditionFailure()
    } catch is API.Issue {}
    card.amount = "-8700"
    let active = try await save(card.input(stored).preview())
    var edit = Billing.Recurrence(active.Rules!.first { $0.ID == card.id }, start: "")
    edit.last = "2032-05-01"
    let ending = try await edit.input(active).preview()
    precondition(ending.Changes?.count == 1 && ending.Changes?.first?.After == nil)
    precondition(ending.Changes?.first?.Before?.Date == "2032-07-10")
    let cancelled = try await save(ending)
    let kept = cancelled.Lines!.filter { $0.Card == "見本カード" }
    precondition(kept.count == 1 && kept.first?.Payment == "2032-04-10")
    edit.last = "2032-03-31"
    edit.changes = [.init(month: "2032-03", payment: "2032-07-19")]
    let postponed = try await edit.input(cancelled).preview()
    precondition(
      postponed.Changes?.first?.Before?.Date == "2032-04-10"
        && postponed.Changes?.first?.After?.Date == "2032-07-19")
    precondition(
      postponed.After.Forecast.Days!.last!.Closing == postponed.Before.Forecast.Days!.last!.Closing)
    let moved = try await save(postponed)
    edit.changes.append(.init(month: "2032-03", skip: true))
    do {
      _ = try edit.input(moved)
      preconditionFailure()
    } catch is API.Issue {}
    print("Recurrence checks passed")
  }
}
