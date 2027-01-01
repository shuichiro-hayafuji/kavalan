import Foundation

@main struct PurchaseCheck {
  static func ledger() async throws -> PurchaseBook { try await API.request("purchases") }
  static func save(_ review: PurchaseBook.Review) async throws -> PurchaseBook {
    precondition(!review.ID.isEmpty)
    let token = FactInput.Token(
      ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
    let one = try await FactInput.confirm(token)
    let two = try await FactInput.confirm(token)
    precondition(one.Version == two.Version)
    let book = try await ledger()
    precondition(book.Version == one.Version)
    return book
  }
  static func matchedBill(_ p: PurchaseBook.Period, _ budget: Basket.Budget) throws {
    let bank = "csv/bank", bill = "bill/A/2032-04"
    let source = FactInput.Event(
      ID: bank, Category: "引落", Date: "2032-04-18", Confidence: "confirmed", Yen: -100)
    let book = PurchaseBook(
      ForecastStart: p.Start,
      Capacity: [bank: .init(Assigned: 25, Remaining: 75, Method: "card", Bill: true)],
      Linked: [bill: bank], Version: "v", Periods: [p], Budgets: [budget], Purchases: [],
      BillOptions: [.init(ID: bill, Card: "A", Payment: source.Date, Remaining: 75, Confirmed: true)],
      BillDates: [source.Date], Payments: [source], Automatic: nil,
      DefaultPolicies: nil, PolicyWindows: nil, Policies: nil)
    var draft = PurchaseBook.Draft(book, period: p)
    draft.method = "card"
    draft.label = "見本"
    draft.amount = "75"
    draft.payment = book.paymentKey(source.ID)
    precondition(draft.paymentLabel(book, source).contains("A 請求（照合済み）"))
    let change = try draft.request(book)
    precondition(change.Purchase?.Purchase.PaymentID == bill && book.source(bill)?.ID == bank)
    draft.amount = "76"
    do {
      _ = try draft.request(book)
      preconditionFailure("割当上限を超過")
    } catch is API.Issue {}
    let old = Basket.Purchase(
      ID: "old", Use: p.Start, Label: "見本", BudgetID: budget.ID, Method: "card",
      PaymentID: bank, Amount: 25)
    let edit = PurchaseBook.Draft(book, period: p, record: old)
    let preserved = try edit.request(book)
    precondition(preserved.Purchase?.Purchase.PaymentID == bank)
  }
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let initial = try await ledger()
    precondition(initial.Version == "demo" && initial.Periods.count == 6)
    let p = initial.Periods[0]
    precondition(p.End == "2032-04-14")
    precondition(p.PurchaseCount == 0 && p.recordedNet == nil)
    try matchedBill(p, initial.budgets(p)[0])
    var item = PurchaseBook.Draft(initial, period: p)
    item.budget = "home"
    item.changeUse("", in: initial)
    item.changeUse(p.End, in: initial)
    precondition(item.budget == "home")
    item.label = "見本の購入"
    item.amount = "8700"
    item.method = "card"
    item.date = "2032-05-08"
    let preview = try await item.request(initial).preview()
    let b = preview.AfterLedger!.budget("home")!
    precondition(b.Limit - b.Spent == -200 && preview.AfterLedger!.Periods[1].Purchases == 0)
    try await FactInput.discard(id: preview.ID)
    let same = try await ledger()
    precondition(same.Version == initial.Version)
    let saved = try await save(item.request(initial).preview())
    precondition(saved.Periods[0].Net == -8700 && saved.Periods[0].Purchases == 8700)
    let use = saved.Periods[0].Cards!
    precondition(saved.Periods[0].IncomeCount == 0 && saved.Periods[0].PurchaseCount == 1)
    precondition(saved.Periods[0].recordedNet == saved.Periods[0].Net)
    precondition(saved.Periods[1].PurchaseCount == 0 && saved.Periods[1].recordedNet == nil)
    let due = saved.Periods[1].Cards!
    precondition(use.Used == 8700 && use.Later == 8700 && use.Due == 0)
    precondition(due.Earlier == 8700 && due.Due == 8700 && due.Used == 0)
    precondition(due.Items.first?.detail == "2032-04-14 利用 → 2032-05-08 引落（見込み）")
    let net = try await BudgetChat().ask("今月と翌月の月間収支を比較して")
    guard let totals = net.last, let detail = totals.Sources?.first else { preconditionFailure() }
    precondition(totals.Text == detail.Detail && net.choose(0) == nil)
    precondition(totals.Text.contains("購入 1件 \(saved.Periods[0].Purchases)円、差引 \(saved.Periods[0].Net)円"))
    precondition(totals.Text.contains("確定入金と購入の登録なし。見込み入金1件は除外"))
    precondition(!totals.Text.contains("見本の購入") && !totals.Text.contains("2032-05-08"))
    let spending = try await BudgetChat().ask("今月と翌月の日用品の購入実績とカード引落を比べて")
    let comparison = spending.last!.Spending!
    precondition(comparison.count == 2 && spending.choose(0) == nil)
    precondition(comparison[0].Purchases == 8700 && comparison[0].Later == 8700)
    precondition(comparison[1].Purchases == 0 && comparison[1].Earlier == 8700 && comparison[1].EstimatedDue == 8700)
    precondition(spending.last!.followUpChoices.contains("食費だけなら？"))
    let narrow = try await spending.ask("食費だけなら？")
    precondition(narrow.last!.LocalPreview == true && narrow.choose(0) == nil)
    precondition(narrow.last!.Spending!.allSatisfy { $0.Category == "食費" && $0.Count == 0 && $0.DueCount == 0 })
    let all = try await narrow.ask("全費目で比較")
    precondition(all.last!.Spending!.first?.Later == 8700 && all.last!.Spending!.last?.EstimatedDue == 8700)
    let pairChat = try await BudgetChat().ask("今月と翌月の日用品を比べて")
    let pair = pairChat.last!.BudgetPairs!.first!
    precondition(pair.Current?.Spent == 8700 && pair.Current?.Remaining == -200)
    precondition(pair.Next?.Spent == 0 && pair.Next?.Remaining == 8500)
    precondition(pair.Delta?.Spent == -8700 && pair.Delta?.Remaining == 8700)
    precondition(pairChat.choose(0) == nil)
    let record = saved.Purchases![0]
    precondition(saved.source(record.PaymentID)?.Date == item.date)
    var duplicate = PurchaseBook.Draft(saved, period: p)
    duplicate.use = item.use
    duplicate.amount = item.amount
    duplicate.label = "見本の購入"
    precondition(duplicate.same(saved))
    do {
      _ = try duplicate.request(saved)
      preconditionFailure()
    } catch is API.Issue {}
    var correction = PurchaseBook.Draft(saved, period: p, record: record)
    correction.changeUse("2032-04-1", in: saved)
    correction.changeUse("2032-04-15", in: saved)
    precondition(correction.budget == "home1" && correction.date == item.date)
    correction.amount = "3300"
    let moving = try await correction.request(saved).preview()
    let impacts = moving.affectedPeriods(record.ID)
    precondition(impacts.count == 2 && impacts[0].purchases == "購入　8,700円 → 0円")
    precondition(impacts[1].purchases == "購入　0円 → 3,300円" && impacts[1].debits == "引落　8,700円 → 3,300円")
    let stillSaved = try await ledger()
    precondition(stillSaved.Version == saved.Version)
    let moved = try await save(moving)
    precondition(moved.Periods[0].Purchases == 0 && moved.Periods[1].Purchases == 3300)
    precondition(moved.budget("home")?.Spent == 0 && moved.budget("home1")?.Spent == 3300)
    precondition(moved.Periods[0].Cards == nil && moved.Periods[1].Cards?.Earlier == 0)
    precondition(moved.Periods[1].Cards?.Due == 3300 && moved.Periods[1].Cards?.Used == 3300)
    precondition(moved.Periods[1].Cards?.Items.count == 1)
    let changed = try await BudgetChat().ask("今月と来月の日用品の予算と実績は？")
    let revised = changed.last!.BudgetPairs!.first!
    precondition(
      revised.Current?.Spent == 0 && revised.Next?.Spent == 3300
        && revised.Delta?.Remaining == -3300)
    let csv =
      Statement.example
      + "\nbank,見本銀行,a,2032-05-08,-3300,引落,confirmed,false\nbank,見本銀行,b,2032-03-15,-5000,チャージ,confirmed,false\nbank,見本銀行,c,2032-03-16,-8000,ATM,confirmed,false"
    let file = try await Statement.parse(moved.Version, csv)
    do {
      _ = try await file.preview([3, 4, 5], distinct: [])
      preconditionFailure("基準日の確認を省略できました")
    } catch let issue as API.Issue {
      precondition(issue.errorDescription?.contains("基準残高") == true)
    }
    let choices = [4: "pending"]
    let match = try await file.preview([3, 4, 5], distinct: [], basisChoices: choices)
    let r = try await file.preview(
      [3, 4, 5], distinct: [], basisChoices: choices, decisions: [match.Pairs![0].decision("same")])
    _ = try await FactInput.confirm(
      .init(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString))
    let linked = try await ledger()
    precondition(linked.source(record.PaymentID)?.Category == "引落")
    precondition(linked.Periods[1].Cards?.Items.first?.Confidence == "confirmed")
    let matched = try await BudgetChat().ask("5月8日から5月8日までの日用品のカード利用と引落は？")
    let dueOnly = matched.last!.Spending!.first!
    precondition(dueOnly.Due == 3300 && dueOnly.EstimatedDue == 0 && dueOnly.Purchases == 0)
    let cancel = PurchaseBook.Draft(linked, period: linked.Periods[1], record: linked.Purchases![0])
    var current = try await save(cancel.request(linked, remove: true).preview())
    precondition(current.Linked == nil && current.Payments!.contains { $0.Category == "引落" })
    for (index, method) in ["charge", "atm"].enumerated() {
      var d = PurchaseBook.Draft(current, period: p)
      d.use = "2032-03-22"
      d.label = "見本"
      d.amount = String(1030 + index)
      d.method = method
      d.budget = "food"
      do {
        _ = try d.request(current)
        preconditionFailure()
      } catch is API.Issue {}
      d.payment = d.eligible(current).first { $0.Category == (index == 0 ? "チャージ" : "ATM") }!.ID
      current = try await save(d.request(current).preview())
    }
    precondition(current.Periods.allSatisfy { $0.Cards == nil })
    precondition(current.Periods[0].Purchases == 2061 && current.Automatic!.isEmpty)
    let charge = current.Purchases!.first { $0.Method == "charge" }!
    var chargeEdit = PurchaseBook.Draft(current, period: p, record: charge)
    precondition(current.Capacity?[charge.PaymentID]?.Remaining == 3970)
    precondition(chargeEdit.allocation(current, charge.PaymentID)?.Remaining == 5000)
    chargeEdit.amount = "5001"
    do {
      _ = try chargeEdit.request(current)
      preconditionFailure()
    } catch is API.Issue {}
    chargeEdit.amount = "5000"
    let full = try await chargeEdit.request(current).preview()
    precondition(full.AfterLedger?.Capacity?[charge.PaymentID]?.Remaining == 0)
    try await FactInput.discard(id: full.ID)
    try await checkMealTransfer()
    let transfers = try await BudgetChat().ask("今月の購入実績と資金移動を比べて")
    guard let total = transfers.last?.Spending?.first?.Mix?.Transfers else { preconditionFailure() }
    precondition(total.ChargeAssigned == 1030 && total.ChargeUnmatched == 3970)
    precondition(total.ATMAssigned == 1031 && total.ATMUnmatched == 6969)
    let change = PurchaseBook.Intake(
      Version: current.Version, Policy: .init(BudgetID: "food", Text: "菓子は控える"))
    let check = try await change.preview()
    precondition(check.BeforePolicy == "" && check.AfterPolicy == "菓子は控える")
    let final = try await save(check)
    precondition(final.Policies?["food"] == "菓子は控える" && final.Policies?["food1"] == nil)
    do {
      _ = try await change.preview()
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.conflict) }
    let question = "3月25日に食費で菓子を870円買う"
    let chat = try await BudgetChat().ask(question)
    precondition(chat.last?.Text.contains("見送り") == true)
    guard let advice = chat.last?.Advice?.first else { preconditionFailure("購入判断なし") }
    // 残予算を31日で割り、端数を先頭から配ったうち、購入前日までの10日分を確保する。
    let available = 34100 - 2061
    let reserved = (available / 31) * 10 + min(available % 31, 10)
    precondition(advice.DailyBeforeUse == reserved && advice.Remaining == available - reserved)
    precondition(advice.After == advice.Remaining - 870)
    let exception = try await chat.ask("今回だけ例外")
    precondition(exception.last?.Text.contains("今回だけ") == true)
    let resumed = try await exception.ask(question)
    precondition(resumed.last?.Text.contains("見送り") == true)
    let update = PurchaseBook.Intake(
      Version: final.Version, Policy: .init(BudgetID: "food", Text: "外食は控える"))
    _ = try await save(update.preview())
    let after = try await BudgetChat().ask(question)
    precondition(
      after.last?.Advice?.first?.Policy == "外食は控える" && after.last?.Text.contains("見送り") == false)
    let day = try await API.read("2032-03-22")
    let command = "見本の支出を1029円に"
    let choicesByName = try await DiaryCorrection.submit(day, command)
    precondition(!choicesByName.Applied && choicesByName.Options?.count == 2)
    let target = choicesByName.Options!.first { $0.Label.contains("1030円") }!
    let result = try await DiaryCorrection.submit(day, command, target: target.Key)
    let corrected = try await ledger()
    precondition(result.Applied && corrected.Periods[0].Purchases == 2060)
    precondition(corrected.Automatic!.isEmpty)
    let common = PurchaseBook.Intake(
      Version: corrected.Version, Policy: .init(BudgetID: "food", Text: "外食は控える", Scope: "default"))
    let baseline = try await save(common.preview())
    precondition(baseline.DefaultPolicies?["食費"] == "外食は控える")
    let pause = PurchaseBook.Intake(
      Version: baseline.Version,
      Policy: .init(
        BudgetID: "food", Text: "", Scope: "window", Start: "2032-04-14", End: "2032-04-15",
        Pause: true))
    let paused = try await save(pause.preview())
    precondition(paused.windows(paused.budget("food1")!).first?.Pause == true)
    let during = try await BudgetChat().ask("4月15日に食費で外食に1200円使っていい？")
    precondition(
      during.last?.Advice?.first?.PolicyScope?.contains("休止") == true
        && during.last?.Advice?.first?.Policy == "")
    let normal = try await during.ask("4月16日に食費で外食に1200円使っていい？")
    precondition(normal.last?.Advice?.first?.Policy == "外食は控える")
    let overview = try await BudgetChat().ask("翌月の食費の予算と方針は？")
    precondition(overview.last?.Text.contains("翌月の方針は休止（2032-04-15）") == true)
    precondition(overview.last?.Text.contains("2032-04-16〜2032-05-14") == true)
    let oneDay = try await overview.ask("では4月15日は？")
    precondition(
      oneDay.last?.Text.contains("対象日の方針は休止") == true && oneDay.last?.Text.contains("外食") == false)
    try await checkReceiptReference()
    print("Purchase checks passed")
  }

  static func checkMealTransfer() async throws {
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "en_US_POSIX")
    formatter.dateFormat = "yyyy-MM-dd"
    let day = "2032-03-25"
    let week: MealWeek = try await API.request("meals?date=" + day)
    let basket: Basket = try await API.request("purchases")
    for (method, label) in [("charge", "チャージ"), ("atm", "ATM")] {
      let row = basket.transfers(method, on: day).first { $0.Category == label }!
      let limit = basket.Capacity![row.ID]!.Remaining
      var draft = MealDraft(date: formatter.date(from: day)!)
      draft.items[0].name = "見本の昼食"
      draft.method = method
      draft.transferID = row.ID
      draft.useReference = true
      draft.payment = draft.bought
      draft.total = String(limit + 1)
      do {
        _ = try draft.build(week, basket)
        preconditionFailure("上限超過")
      } catch is API.Issue {}
      draft.total = "380"
      let payload = try draft.build(week, basket)
      precondition(payload.Purchase?.Purchase.PaymentID == row.ID)
      precondition(payload.Purchase?.PaymentDate == "" && payload.Food.Reference == nil)
      let result: MealReview = try await API.request("facts/review", body: JSONEncoder().encode(payload))
      precondition(!result.ID.isEmpty)
      try await FactInput.discard(id: result.ID)
      draft.method = method == "charge" ? "atm" : "charge"
      do {
        _ = try draft.build(week, basket)
        preconditionFailure("別の支払方法")
      } catch is API.Issue {}
    }
  }

  static func checkReceiptReference() async throws {
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "en_US_POSIX")
    formatter.dateFormat = "yyyy-MM-dd"
    for first in [true, false] {
      let source = "見本"
      let ref = first ? "test-a" : "test-b"
      let amount = first ? 446 : 447
      let kind = first ? "card_payment" : "bank"
      let date = first ? "2032-04-09" : "2032-04-10"
      let paid = first ? "2032-05-12" : date
      let path = "meals?date=" + date
      var draft = MealDraft(date: formatter.date(from: date)!)
      draft.items[0].name = "見本の食品"
      draft.total = String(amount)
      draft.method = first ? "card" : "debit"
      draft.payment = formatter.date(from: paid)
      draft.csvKind = kind
      draft.useReference = true
      draft.csvSource = " " + source
      let start: MealWeek = try await API.request(path)
      let current: Basket = try await API.request("purchases")
      do {
        _ = try draft.build(start, current)
        preconditionFailure("missing reference")
      } catch is API.Issue {}
      draft.transactionID = ref + " "
      draft.mealOnly = true
      let omitted = try draft.build(start, current)
      precondition(omitted.Food.Reference == nil)
      draft.mealOnly = false
      for receipt in [first, !first] {
        let week: MealWeek = try await API.request(path)
        let token: FactInput.Token
        if receipt {
          let basket: Basket = try await API.request("purchases")
          let payload = try draft.build(week, basket)
          precondition(payload.Food.Reference?.ID == ref && payload.Food.Reference?.Source == source)
          let result: MealReview = try await API.request("facts/review", body: JSONEncoder().encode(payload))
          precondition(result.Pairs?.isEmpty != false && !result.ID.isEmpty)
          precondition(result.ReceiptReference == (first ? "pending" : "matched"))
          precondition((result.MatchedDebits?.count ?? 0) == (first ? 0 : 1))
          token = .init(ID: result.ID, Version: result.Version, OperationID: UUID().uuidString)
        } else {
          let csv = "kind,source,id,date,yen,category,confidence,included\n" +
            "\(kind),\(source),\(ref),\(paid),-\(amount),食費,confirmed,false\n"
          let statement = try await Statement.parse(week.Version, csv)
          let result = try await statement.preview([0], distinct: [])
          precondition(!result.ID.isEmpty && (result.MatchedDebits?.count ?? 0) == (first ? 1 : 0))
          token = .init(ID: result.ID, Version: result.Version, OperationID: UUID().uuidString)
        }
        _ = try await FactInput.confirm(token)
      }
      let after: Basket = try await API.request("purchases")
      precondition(after.Linked?["purchase/" + draft.id]?.hasPrefix("csv/") == true)
      precondition(after.Purchases?.count == (current.Purchases?.count ?? 0) + 1)
      let final: MealWeek = try await API.request(path)
      precondition(final.lot(for: draft.items[0].id)?.PurchaseID == draft.id)
      precondition(final.Remaining[draft.items[0].id] == 0)
    }
  }
}
