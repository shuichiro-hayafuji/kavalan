#if KAVALAN_SWIFT_CHECK
  import Foundation

  // 同じ架空の家計で、前の操作の結果を次の画面が読み取れることを確かめる。
  @main struct FinanceJourneyCheck {
    static func main() async throws {
      let initial = try await Cash.load()
      precondition(initial.Version == "demo" && initial.PlannedFunding.Total == 5200)
      let csv = """
        kind,source,id,date,yen,category,confidence,included
        bank,sample,one,2032-03-23,-200,雑費,confirmed,false
        """
      let statement = try await Statement.parse(initial.Version, csv)
      let selected = try await statement.preview([0], distinct: [])
      let saved = try await FactInput.confirm(
        .init(ID: selected.ID, Version: selected.Version, OperationID: UUID().uuidString))
      let batch = try await FactInput.extract("4月3日に交通費を2400円支払い\n副業で8000円入金")
      precondition(batch.Version == saved.Version)
      var rows = batch.Groups.map { FactInput.Draft($0.Choices![0]) }
      rows[0].value.Select = true
      rows[1].value.Select = true
      let review = try await FactInput.review(batch.Version, rows)
      let committed = try await FactInput.confirm(
        .init(ID: review.ID, Version: review.Version, OperationID: UUID().uuidString))
      let before = try await Cash.load()
      precondition(before.Version == committed.Version && before.PlannedFunding.Total == 7800)
      precondition(before.excluded(true).contains { $0.Category == "副業" && $0.Date.isEmpty })
      let chat = try await BudgetChat().ask("食費は維持して、交際費を14800円に")
      let follow = try await chat.ask("15000円なら？")
      guard let selection = follow.choose(0), let proposal = follow.last?.Proposals?.first?.Result
      else { preconditionFailure("予算案なし") }
      precondition(proposal.Version == before.Version && proposal.Differences.count == 1)
      let pending = try await Cash.load()
      precondition(pending.Version == before.Version && pending.PlannedFunding.Total == 7800)
      let receipt = try await BudgetChat.apply(selection)
      let after = try await Cash.load()
      precondition(receipt.Version == after.Version && after.PlannedFunding.Total == 1100)
      precondition(after.Required.Days.map(\.Closing) == before.Required.Days.map(\.Closing))
      precondition(
        after.Planned.Days.map(\.Closing) == proposal.Proposed.Forecast.Days.map(\.Closing))
      precondition(after.Budgets?.first { $0.ID == "food" }?.Limit == 34100)
      let trial = try await FundingPreview.preview(
        after, TransferDraft.date("2032-04-14"), [], [], trial: "1100")
      precondition(trial.Current.Total == 1100 && trial.Proposed.Total == 0)
      let reimport = try await Statement.parse(after.Version, csv)
      precondition(reimport.Rows.first?.Status == "registered" && !reimport.available(0))
      let final = try await Cash.load()
      precondition(final.Version == after.Version && final.PlannedFunding.Total == 1100)
    }
  }
#endif
