import Foundation

@main struct BudgetCheck {
  private static func checkExpenseOverlap() async throws {
    let held = try await BudgetChat().ask("4月14日まで、3月27日に旅行費13800円なら？")
    precondition(held.last?.ExpenseHeld == true && held.last?.ExpensePlans == nil)
    precondition(held.last?.followUpChoices == ["追加せずに残高を確認", "別の支出として再試算"])
    let unchanged = try await held.ask("追加せずに残高を確認")
    precondition(unchanged.last?.ExpensePlans?.count == 1)
    precondition(unchanged.last?.ExpensePlans?.first?.Plan.Total == 5200)
    let again = try await unchanged.ask("13800円なら？")
    precondition(again.last?.ExpenseHeld == true)
    let distinctExpense = try await again.ask("別の支出として再試算")
    precondition(distinctExpense.last?.ExpensePlans?.last?.Plan.Total == 19000)
    precondition(distinctExpense.last?.ExpensePlans?.last?.Draft?.Row.Candidate.Distinct == false)
  }

  private static func checkResume() throws {
    let id = String(repeating: "a", count: 32)
    func card(_ deadline: String, revision: Int = 3) -> BudgetChat.Recent {
      .init(ThreadID: id, Version: "v", Title: "試算の続き", ExpiresAt: deadline, Revision: revision)
    }
    let future = "2099-03-30T02:03:00.123456Z"
    for stamp in [future, "2099-03-30T02:03:00Z"] {
      let chat = try card(stamp).resume(version: "v")
      precondition(chat.id == id && chat.revision == 3 && chat.last == nil)
    }
    precondition((try? card(future).resume(version: "old")) == nil)
    precondition((try? card(future, revision: 0).resume(version: "v")) == nil)
    precondition((try? card("2020-03-30T00:00:00Z").resume(version: "v")) == nil)
    precondition((try? card("invalid").resume(version: "v")) == nil)
  }

  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    try checkResume()
    let external = try JSONDecoder().decode(BudgetChat.Reply.self, from: Data(
      #"{"Text":"回答","Version":"v","Revision":1,"Disclosure":{"Route":"chatgpt","Calls":2,"Previous":1,"Results":1}}"#.utf8))
    precondition(external.disclosureText == "ChatGPTに質問を送信しました。通信は2回、送信した会話履歴は1往復分、照会・試算結果は1件です。")
    let legacy = try JSONDecoder().decode(BudgetChat.Reply.self, from: Data(
      #"{"Text":"回答","Version":"v","Revision":1}"#.utf8))
    precondition(legacy.disclosureText.contains("確認できません"))
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    try await checkExpenseOverlap()
    let alternatives = try await BudgetChat().ask("4月5日に宿泊費を5万円か3万円払うなら、4月14日まで資金は足りる？")
    guard let options = alternatives.last?.ExpensePlans else { preconditionFailure() }
    precondition(options.map(\.Amount) == [0, 50000, 30000])
    precondition(options.map { $0.Plan.Total } == [5200, 55200, 35200])
    precondition(options[0].Draft == nil)
    precondition(options[2].Draft?.Row.Candidate.Fact.Yen == -30000)
    precondition(options[2].Draft?.Row.Candidate.Fact.Date == "2032-04-05")
    precondition(options[2].Plan.Deadlines?.first?.Additional == 25300)
    precondition(options[2].Plan.Deadlines?.last?.Cumulative == 35200)
    precondition(options[2].Plan.Periods[0].WorstDate == "2032-04-14")
    let dates = try await BudgetChat().ask("月末と家計期間末と給料日前日の残高を比較して")
    guard let datesReply = dates.last, let sources = datesReply.Sources else { preconditionFailure() }
    precondition(sources.count == 3)
    for (index, rows) in [initial.MonthEnds, initial.PeriodEnds, initial.BeforePaydays].enumerated() {
      guard let rows, !rows.isEmpty else { preconditionFailure() }
      for row in rows {
        let value = "\(row.Date)　必須支出のみ \(row.Required)円、予算込み \(row.Planned)円"
        precondition(sources[index].Detail.contains(value) && datesReply.Text.contains(value))
      }
    }
    let room = try await BudgetChat().ask("食費を維持して、交際費は副業なしでいくら使える？")
    let facts = room.last!.FactWindows!.first!
    precondition(facts.Start == initial.start && facts.End == initial.end && facts.Warning == nil)
    precondition(facts.Periods?.count == 6 && facts.Periods?[0].Missing == "入金0件")
    precondition(facts.Periods?[1].Missing == nil && facts.Periods?[1].EstimatedIncome == 1)
    precondition(facts.Periods?[5].End == initial.end)
    precondition(facts.income == "入金　確定 0件 ・ 見込み 5件")
    precondition(facts.expense == "出金　確定 1件 ・ 見込み 5件")
    let social = room.last!.Rooms!.first!
    precondition(social.UnknownFacts == 1 && social.Unknown.Income == 1)
    precondition(social.Unknown.Undated == 1 && social.Unknown.Debit == 0)
    precondition(social.Unknown.MissingAmount == 0 && social.Unknown.Zero == 0)
    precondition(social.EstimatedIncomes == 5 && social.WithoutIncome != nil)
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
    precondition(preview.Impact.Unknown?.Income == 1 && saved.Unknown?.Income == 1)
    precondition(saved.WithoutIncome != nil && saved.WithoutIncome?.Total == preview.Impact.WithoutIncome?.Proposed.Total)
    precondition(saved.WithoutIncome?.FirstDeadline == preview.Impact.WithoutIncome?.Proposed.FirstDeadline)
    let retry = try await BudgetChat.apply(selected)
    precondition(retry.Unknown?.Undated == 1 && retry.WithoutIncome?.Total == saved.WithoutIncome?.Total)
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
    let refreshed = try await alternatives.recheckExpense(2)
    precondition(refreshed.last?.ExpensePlans?.map(\.Amount) == [0, 30000])
    precondition(refreshed.last?.Version == after.Version)
    let less = try await refreshed.ask("2万円なら？")
    precondition(less.last?.Text.contains("2032-04-14") == true)
    precondition(less.last?.ExpensePlans?.last?.Draft?.Row.Candidate.Fact.Date == "2032-04-05")
    let ambiguous = try await BudgetChat().ask("交際費と食費を12000円に")
    precondition(ambiguous.choose(0) == nil)
    let funding = try await BudgetChat().ask("副業はいつ必要？")
    precondition(funding.last?.Funding?.first?.Current.Total == after.PlannedFunding.Total)
    let shopping = try await BudgetChat().ask("3月20日に食費で1200円買う。カード引落は4月10日")
    precondition(shopping.last?.Advice?.first?.Amount == 1200)
    let pair = try await BudgetChat().ask("今月と翌月の食費を比べて")
    precondition(pair.last?.PairPrompt == "month")
    let amount = try await pair.ask("３５，０００円なら？")
    precondition(
      amount.last?.LocalPreview == true && amount.last?.PairPrompt == "month"
        && amount.choose(0) == nil)
    let proposal = try await amount.ask("翌月だけ変更して")
    let invalid = proposal.choose(0)!
    precondition(proposal.last?.Proposals?.first?.Result.Differences.first?.After == 35000)
    let revised = try await proposal.ask("36000円なら？")
    let change = revised.last!.Proposals![0].Result
    precondition(
      change.Differences.count == 1 && change.Differences[0].ID == "food1"
        && change.Differences[0].After == 36000)
    let unchanged = try await Cash.load()
    precondition(unchanged.Version == after.Version)
    do {
      _ = try await BudgetChat.apply(invalid)
      preconditionFailure()
    } catch is API.Issue {}
    let receipt = try await BudgetChat.apply(revised.choose(0)!)
    let final = try await Cash.load()
    precondition(final.Version == receipt.Version && receipt.Differences == change.Differences)
    precondition(final.Planned.Days.map(\.Closing) == change.Proposed.Forecast.Days.map(\.Closing))
    precondition(final.Required.Days.map(\.Closing) == after.Required.Days.map(\.Closing))
    let keepFood = try await BudgetChat().ask("食費は維持して、交際費を14800円に")
    let deadlines = try await keepFood.ask("食費を維持したまま、この案だと副業はいくら必要？")
    let plans = deadlines.last!.Funding!.first!
    let impact = keepFood.last!.Proposals!.first!.Result.Impact
    precondition(
      plans.BudgetPreview == true && plans.Current.Total == impact.Current.Total
        && plans.Proposed.Total == impact.Proposed.Total)
    precondition(deadlines.choose(0) != nil && deadlines.last?.LocalPreview == true)
    let stress = try await deadlines.ask("この案で見込み入金を除くと副業はいつまでにいくら必要？")
    let stressPlans = stress.last!.Funding!.first!
    precondition(
      stressPlans.ExcludeEstimatedIncome
        && stressPlans.Current.Total == impact.WithoutIncome?.Current.Total
        && stressPlans.Proposed.Total == impact.WithoutIncome?.Proposed.Total)
    let split = try await stress.ask("副業の最短入金日は2032-04-12")
    let fundingSplit = split.last!.Funding!.first!
    precondition(fundingSplit.AvailableFrom == "2032-04-12" && fundingSplit.ExcludeEstimatedIncome)
    for plan in [fundingSplit.Current, fundingSplit.Proposed] {
      let dues = plan.Deadlines ?? []
      precondition(
        plan.BeforeAvailable
          == dues.filter { $0.Date < fundingSplit.AvailableFrom }.reduce(0) { $0 + $1.Additional })
      precondition(
        plan.Total - plan.BeforeAvailable
          == dues.filter { $0.Date >= fundingSplit.AvailableFrom }.reduce(0) { $0 + $1.Additional })
    }
    let later = try await split.ask("では4月16日なら？")
    let second = later.last!.Funding!.first!
    precondition(
      second.Proposed.Total == fundingSplit.Proposed.Total && second.AvailableFrom == "2032-04-16")
    precondition(
      second.Proposed.BeforeAvailable >= fundingSplit.Proposed.BeforeAvailable
        && later.choose(0) != nil)
    let partial = try await later.ask("この案で日用品の一部を翌月のカード引落に回すと？")
    precondition(partial.last!.Funding?.isEmpty != false)
    let cardAmountReply = try await partial.ask("500円、手数料10円")
    precondition(cardAmountReply.last!.Funding?.isEmpty != false)
    let shift = try await cardAmountReply.ask("4月17日")
    let shifted = shift.last!.Funding!.first!
    precondition(shifted.Current.Total == second.Proposed.Total && shifted.ExcludeEstimatedIncome)
    precondition(shifted.Moves?.first?.Payment == "2032-04-17" && shifted.Moves?.first?.Fee == 10)
    precondition(shifted.AvailableFrom == second.AvailableFrom && shift.choose(0) != nil)
    let trial = try await shift.ask("2032-04-16に副業手取り123円")
    let tested = trial.last!.Funding!.first!
    precondition(tested.TrialNet == 123 && tested.Moves?.first?.Fee == 10)
    precondition(tested.Proposed.BeforeAvailable == shifted.Proposed.BeforeAvailable)
    let restored = try await trial.ask("仮の副業入金を解除")
    precondition(restored.last!.Funding!.first!.Proposed.Total == shifted.Proposed.Total)
    let dateChoice = try await restored.ask("4月20日なら？")
    precondition(dateChoice.last!.followUpChoices == ["カードの引落日", "副業の最短入金日", "変更しない"])
    let newDate = try await dateChoice.ask("カードの引落日")
    let amountChoice = try await newDate.ask("40円なら？")
    precondition(amountChoice.last!.followUpChoices == ["カード払いの金額", "手数料", "変更しない"])
    let newFee = try await amountChoice.ask("手数料")
    let revisedCardPlan = newFee.last!.Funding!.first!
    precondition(revisedCardPlan.AvailableFrom == shifted.AvailableFrom && revisedCardPlan.ExcludeEstimatedIncome)
    precondition(revisedCardPlan.Moves?.first?.Payment == "2032-04-20" && revisedCardPlan.Moves?.first?.Fee == 40)
    precondition(revisedCardPlan.Moves?.first?.Amount == 500 && newFee.choose(0) != nil)
    let combinedCardChat = try await BudgetChat().ask(
      "交際費を22000円にして、日用品のうち500円を4月17日のカード引落に回すと、手数料10円")
    let combinedCardPlan = combinedCardChat.last!.Funding!.first!
    precondition(combinedCardPlan.BudgetPreview == true && combinedCardPlan.Moves?.first?.Fee == 10)
    precondition(combinedCardPlan.Moves?.first?.BudgetID == "home" && combinedCardChat.choose(0) != nil)
    let freeFollowUp = try await combinedCardChat.ask(
      "さっきの案でカード払いを600円にして、手数料なし、見込み入金を除いて再計算して")
    let freeFollowPlan = freeFollowUp.last!.Funding!.first!
    precondition(freeFollowPlan.ExcludeEstimatedIncome && freeFollowPlan.Moves?.first?.Fee == 0)
    precondition(freeFollowPlan.Moves?.first?.Amount == 600 && freeFollowPlan.Moves?.first?.Payment == "2032-04-17")
    precondition(freeFollowUp.choose(0) != nil)
    let reloaded = try await Cash.load()
    precondition(reloaded.Version == final.Version)
    let held = try await freeFollowUp.ask("見込み入金を含めると")
    let overlap = try await held.ask("2032-04-15に副業手取り81000円")
    precondition(overlap.last?.Funding?.first?.HeldTrial == 81000)
    let separate = try await overlap.ask("別の収入として再試算")
    let combined = separate.last!.Funding!.first!
    precondition(combined.DistinctTrial == true && combined.TrialNet == 81000 && combined.Moves?.first?.Amount == 600)
    let budgetOnly = separate.last!.Proposals![0].Result
    let applied = try await BudgetChat.apply(separate.choose(0)!)
    let readBack = try await Cash.load()
    precondition(applied.Version == readBack.Version && applied.Differences == budgetOnly.Differences)
    precondition(readBack.Planned.Days.map(\.Closing) == budgetOnly.Proposed.Forecast.Days.map(\.Closing))
    precondition(readBack.Required.Days.map(\.Closing) == reloaded.Required.Days.map(\.Closing))
    precondition(readBack.EstimatedIncome?.map(\.ID) == reloaded.EstimatedIncome?.map(\.ID))
    for b in readBack.Budgets! {
      let old = reloaded.Budgets!.first { $0.ID == b.ID }!
      precondition(b.Limit == (b.ID == "social" ? 22000 : old.Limit))
    }
    let reserved = try await BudgetChat().ask("2032年3月15日から未設定の交通費を4800円で試算")
    _ = try await BudgetChat.apply(reserved.choose(0)!)
    let move = try await BudgetChat().ask("確保済みの交通費を2032-04-18に一括")
    let shiftedBudget = move.last!.Proposals![0].Result
    precondition(shiftedBudget.affected.map(\.Start) == ["2032-03-15", "2032-04-15"])
    precondition(shiftedBudget.Differences.first?.Hold?.Payment == "2032-04-18")
    _ = try await BudgetChat.apply(move.choose(0)!)
    let changed = try await Cash.load()
    precondition(changed.Required.Days.map(\.Closing) == readBack.Required.Days.map(\.Closing))
    precondition(changed.Planned.Days.map(\.Closing) == shiftedBudget.Proposed.Forecast.Days.map(\.Closing))
    let revisePayment = try await BudgetChat().ask("2032-03-15からの交通費の予算を2032-05-20に一括")
    let revisedSchedule = revisePayment.last!.Proposals![0].Result
    precondition(revisedSchedule.affected.map(\.Start) == ["2032-03-15", "2032-04-15", "2032-05-15"])
    precondition(revisedSchedule.Differences.first?.Hold?.PreviousPayment == "2032-04-18")
    _ = try await BudgetChat.apply(revisePayment.choose(0)!)
    let finalSchedule = try await Cash.load()
    precondition(finalSchedule.Required.Days.map(\.Closing) == changed.Required.Days.map(\.Closing))
    precondition(finalSchedule.Planned.Days.map(\.Closing) == revisedSchedule.Proposed.Forecast.Days.map(\.Closing))
    precondition(finalSchedule.Budgets?.first { $0.Category == "交通費" }?.Payment == "2032-05-20")
    print("budget OK")
  }
}
