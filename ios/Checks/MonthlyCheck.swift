import Foundation

@main struct MonthlyCheck {
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    let empty = try await Monthly.analyze(initial.Version, "")
    precondition((empty.Candidates ?? []).isEmpty)
    do {
      _ = try await Monthly.analyze(initial.Version, Statement.example)
      preconditionFailure()
    } catch let issue as API.Issue { precondition(issue.localizedDescription.contains("1行目")) }
    let csv = Monthly.sample + "\ncard,見本カード,c2,2032-02-29,配信A,945\nbank,見本銀行,b3,2032-03-22,会費B,990"
    let analysis = try await Monthly.analyze(initial.Version, csv)
    precondition(analysis.Inspected == 9 && analysis.Ignored == 2)
    precondition(analysis.NeedsReview?.count == 1)
    let ambiguous = analysis.NeedsReview!.first!
    precondition(ambiguous.First.isEmpty && ambiguous.History.count == 3)
    precondition(ambiguous.History[1].Date == ambiguous.History[2].Date)
    var rows = analysis.Candidates!.map(Monthly.Draft.init)
    precondition(rows.map { $0.candidate.Kind } == ["bank", "card", "wallet"])
    precondition(rows[0].amount == "915" && rows[1].first == "2032-03-31")
    do {
      _ = try Monthly.request(analysis, csv, rows)
      preconditionFailure()
    } catch is API.Issue {}
    rows[0].selection = "once"
    rows[2].selection = "cancelled"
    let classifications = try await Monthly.request(analysis, csv, rows).preview()
    precondition(!classifications.ID.isEmpty && (classifications.Changes ?? []).isEmpty)
    precondition(
      classifications.Before.Forecast.Days!.map(\.Closing)
        == classifications.After.Forecast.Days!.map(\.Closing))
    try await FactInput.discard(id: classifications.ID)
    rows[1].selection = "continue"
    do {
      _ = try Monthly.request(analysis, csv, rows)
      preconditionFailure()
    } catch is API.Issue {}
    rows[1].day = "12"
    rows[1].amount = "960"
    let preview = try await Monthly.request(analysis, csv, rows).preview()
    let lines = preview.Schedule.Lines!
    precondition(lines.count == 6 && lines[0].Payment == "2032-04-12" && lines[0].Yen == -960)
    precondition(
      preview.After.Forecast.Days!.last!.Closing == initial.Planned.Days.last!.Closing - 5760)
    let token = FactInput.Token(
      ID: preview.ID, Version: preview.Version, OperationID: UUID().uuidString)
    let result = try await FactInput.confirm(token)
    let again = try await FactInput.confirm(token)
    precondition(result.Version == again.Version)
    let saved = try await Monthly.analyze(result.Version, csv)
    let reviewed = saved.Candidates!
    precondition(reviewed.map(\.Previous) == ["once", "continue", "cancelled"])
    let desk: Billing.Desk = try await API.request("schedule")
    precondition(desk.Rules?.count == 1 && desk.Rules?.first?.Yen == -960)
    do {
      _ = try await Monthly.request(analysis, csv, rows).preview()
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.conflict) }
    let other = csv + "\ncard,別カード,x1,2032-01-20,配信A,960\ncard,別カード,x2,2032-02-20,配信A,960"
    let matched = try await Monthly.analyze(result.Version, other)
    var overlap = Monthly.Draft(matched.Candidates!.first { $0.Source == "別カード" }!)
    overlap.selection = "continue"
    overlap.day = "12"
    precondition(overlap.candidate.Matches?.isEmpty == false)
    do {
      _ = try Monthly.request(matched, other, [overlap])
      preconditionFailure()
    } catch is API.Issue {}
    overlap.distinct = true
    let separate = try await Monthly.request(matched, other, [overlap]).preview()
    precondition(!separate.ID.isEmpty)
    try await FactInput.discard(id: separate.ID)
    let splitCSV = csv + "\ncard,見本カード,s1,2032-01-19,配信A,790\ncard,見本カード,s2,2032-02-19,配信A,790"
    let split = try await Monthly.analyze(result.Version, splitCSV)
    let relatedCards = (split.Candidates ?? []).filter { $0.Merchant == "配信A" }
    precondition(relatedCards.count == 2)
    for item in relatedCards {
      precondition(item.Previous.isEmpty && item.Related?.first?.description == "月に1回　継続")
      precondition(item.Matches?.count == 1)
      var duplicate = Monthly.Draft(item)
      duplicate.day = "12"
      duplicate.selection = "continue"
      do {
        _ = try Monthly.request(split, splitCSV, [duplicate])
        preconditionFailure()
      } catch is API.Issue {}
    }
    print("Monthly checks passed")
  }
}
