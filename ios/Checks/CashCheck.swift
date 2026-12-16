import Foundation

@main struct CashCheck {
  static func main() async throws {
    let crossing = Cash.Period(
      Start: "2034-12-15", End: "2035-01-14", FirstGap: "", WorstDate: "",
      MaxGap: 0, Additional: 0, Closing: 0, Cumulative: 0)
    precondition(crossing.label == "2034-12-15 〜 2035-01-14")
    let cash = try await Cash.load()
    precondition(cash.Pending?.text == "日付未定 1件")
    precondition(cash.PlannedFunding.Periods.first?.label == "2032-03-15 〜 04-14")
    precondition(cash.PlannedFunding.Periods.count == 6 && cash.MonthEnds?.count == 6)
    precondition(
      cash.RequiredAlerts.firstDate == nil && cash.PlannedAlerts.firstDate == "2032-04-10")
    precondition(cash.excluded(true).contains { $0.Date.isEmpty && $0.Reason == "日付未確認" })
    for planned in [false, true] {
      let report = planned ? cash.Planned : cash.Required
      let funding = planned ? cash.PlannedFunding : cash.RequiredFunding
      let periods = cash.periodReviews(planned)
      precondition(periods.count == 6 && periods.last?.period.End == "2032-09-14")
      precondition(periods.allSatisfy { $0.missing.isEmpty && $0.awaiting.isEmpty })
      precondition(periods.flatMap { $0.days }.map(\.Date) == report.Days.filter {
        $0.Closing < 0 || $0.DebitFirstGap > 0
      }.map(\.Date))
      if planned {
        precondition(periods[0].days.first?.Date == "2032-04-10")
        precondition(periods[1].days.first?.Date == "2032-04-15" && periods[1].debitCount > 0)
      }
      precondition(Cash.PeriodBalance.amount("-10000000000000000000") == "-10,000,000,000,000,000,000円")
      var opening = cash.Balance.Yen
      for item in periods {
        let b = cash.PeriodBalances![item.period.Start]!
        precondition(b.End == item.period.End)
        let groups = b.sources(planned)
        precondition(groups.contains { $0.Kind == "budget" } == planned)
        for group in groups {
          precondition(group.Lines.allSatisfy { item.period.contains($0.Date) })
          precondition(group.Lines.reduce(0) { $0 + Int($1.Yen)! } == Int(group.Total))
        }
        for (kind, total) in [("income", b.Income), ("expense", b.Expense), ("budget", planned ? b.Allocation : "0")] {
          precondition(groups.filter { $0.Kind == kind }.reduce(0) { $0 + Int($1.Total)! } == Int(total))
        }
        precondition(Int(planned ? b.PlannedOpening : b.RequiredOpening) == opening)
        opening += Int(b.Income)! + Int(b.Expense)!
        if planned { opening += Int(b.Allocation)! }
        precondition(opening == item.period.Closing)
        precondition(Int(planned ? b.PlannedClosing : b.RequiredClosing) == opening)
      }
      var balance = cash.Balance.Yen
      var total = 0
      for day in report.Days {
        for row in cash.included(day.Date, planned) { balance += row.Yen! }
        precondition(day.Closing == balance)
        total += day.Additional
        precondition(total >= (-balance))
      }
      precondition(total == funding.Total)
    }
    let available = TransferDraft.date("2032-04-15")!
    let draft = TransferDraft(
      budgetID: "home", amount: "8500", fee: "120", payment: TransferDraft.date("2032-04-20")!)
    let preview = try await FundingPreview.preview(cash, available, [draft], [])
    precondition(preview.Current.BeforeAvailable == 5200 && preview.Proposed.BeforeAvailable == 0)
    precondition(
      preview.Proposed.Periods[0].Closing == 3300
        && preview.Proposed.Periods[1].Closing == preview.Current.Periods[1].Closing - 120)
    do {
      _ = try await FundingPreview.preview(cash, available, [draft, draft], [])
      preconditionFailure()
    } catch is API.Issue {}
    var high = draft
    high.amount = "8501"
    var early = draft
    early.payment = TransferDraft.date("2032-03-15")!
    var late = draft
    late.payment = TransferDraft.date("2032-09-15")!
    var negative = draft
    negative.fee = "-1"
    for invalid in [high, early, late, negative] {
      do {
        _ = try await FundingPreview.preview(cash, available, [invalid], [])
        preconditionFailure()
      } catch is API.Issue {}
    }
    let input = FundingPreview.Input(
      Version: "outdated", AvailableFrom: "", ExcludeEstimatedIncome: false, Delays: [], Moves: [])
    do {
      let _: FundingPreview = try await API.request(
        "consult/funding", body: JSONEncoder().encode(input))
      preconditionFailure()
    } catch let e as API.Issue {
      precondition(e.localizedDescription.contains("更新"))
    }
    let all = try await FundingPreview.preview(cash, nil, [], [], excludeAll: true)
    precondition(
      all.ExcludeEstimatedIncome && all.ExcludedCount == 5 && all.Proposed.Total == 395700)
    precondition(all.Proposed.Periods.count == 6 && all.Current.Total == 5200)
    let trial = try await FundingPreview.preview(
      cash, TransferDraft.date("2032-04-12"), [], [], trial: "3000")
    precondition(
      trial.TrialNet == 3000 && trial.Proposed.BeforeAvailable == 1900
        && trial.Proposed.Total == 2200)
    precondition(
      trial.Current.Total == 5200 && trial.Proposed.Deadlines?.last?.Date == "2032-04-14")
    do {
      _ = try await FundingPreview.preview(cash, nil, [], [], trial: "3000")
      preconditionFailure()
    } catch is API.Issue {}
    precondition(trial.TrialIncome?.Row.Candidate.Fact.Yen == 3000)
    precondition(trial.TrialIncome?.Row.Candidate.Fact.Confidence == "estimated")
    let held = try await FundingPreview.preview(cash, available, [], [], trial: "81000")
    precondition(
      held.HeldTrial == 81000 && held.TrialNet == nil && held.Proposed.Total == held.Current.Total)
    precondition(held.TrialIncome == nil)
    let separate = try await held.confirmDistinct()
    precondition(separate.TrialIncome?.Row.Status == "review")
    precondition(separate.TrialIncome?.Row.Candidate.Distinct == false)
    precondition(
      separate.DistinctTrial == true
        && separate.Proposed.Periods[1].Closing == held.Current.Periods[1].Closing + 81000)
    let unchanged = try await Cash.load()
    precondition(
      unchanged.Version == cash.Version
        && unchanged.PlannedFunding.Total == cash.PlannedFunding.Total)
    print("cash OK", cash.Planned.Days.count, cash.PlannedFunding.Periods.count)
  }
}
