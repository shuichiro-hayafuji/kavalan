import Foundation

@main struct BudgetCheck {
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    let q = try await BudgetChat().ask("食費はそのまま、4月15日からの交際費を14800円に")
    let stale = q.choose(0)!
    let next = try await q.ask("15000円なら？")
    let selected = next.choose(0)!
    let preview = next.last!.Proposals![0].Result
    precondition(
      preview.affected.map(\.Start) == ["2032-04-15"] && preview.Differences.count == 1
        && preview.Differences[0].After == 15000)
    let before = try await Cash.load()
    precondition(
      before.Version == initial.Version
        && before.Planned.Days.map(\.Closing) == initial.Planned.Days.map(\.Closing))
    do {
      _ = try await BudgetChat.apply(stale)
      preconditionFailure()
    } catch is API.Issue {}
    let saved = try await BudgetChat.apply(selected)
    let retry = try await BudgetChat.apply(selected)
    let after = try await Cash.load()
    precondition(
      saved.Version == retry.Version && saved.Version == after.Version
        && saved.Differences == preview.Differences)
    precondition(after.Planned.Days.map(\.Closing) == preview.Proposed.Forecast.Days.map(\.Closing))
    precondition(after.Required.Days.map(\.Closing) == initial.Required.Days.map(\.Closing))
    for b in after.Budgets! {
      let old = initial.Budgets!.first { $0.ID == b.ID }!
      precondition(b.Limit == (b.ID == preview.Differences[0].ID ? 15000 : old.Limit))
    }
    let ambiguous = try await BudgetChat().ask("交際費と食費を12000円に")
    precondition(ambiguous.choose(0) == nil)
    let funding = try await BudgetChat().ask("副業はいつ必要？")
    precondition(funding.last?.Funding?.first?.Current.Total == after.PlannedFunding.Total)
    let shopping = try await BudgetChat().ask("3月20日に食費で1200円買う。カード引落は4月10日")
    precondition(shopping.last?.Advice?.first?.Amount == 1200)
    print("budget OK")
  }
}
