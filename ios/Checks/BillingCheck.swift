import Foundation

@main struct BillingCheck {
  struct Rule: Encodable {
    let ID = "ticket", Category = "見本定期", Card = "デモ", First = "2032-03-21", Last = "2032-03-21"
    let Every = 3, MonthsLater = 1, PaymentDay = 17, Yen = -6100
  }
  struct Seed: Encodable {
    let Version: String
    let Rules = [Rule()]
  }
  static func save(_ review: Billing.Review) async throws -> FactInput.Result {
    precondition(!review.ID.isEmpty)
    let token = FactInput.Token(
      ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
    let result = try await FactInput.confirm(token)
    let again = try await FactInput.confirm(token)
    precondition(again.Version == result.Version)
    return result
  }
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    let rule: Billing.Review = try await API.request(
      "facts/schedule", body: JSONEncoder().encode(Seed(Version: initial.Version)))
    _ = try await save(rule)
    let desk: Billing.Desk = try await API.request("schedule")
    let key = desk.Lines![0].Key
    precondition(desk.Lines![0].Payment == "2032-04-17")
    var april = Billing.Draft(nil, date: "2032-04-18")
    april.name = "デモ"
    april.amount = "7200"
    april.confirmed = true
    var may = Billing.Draft(nil, date: "2032-05-18")
    may.name = "デモ"
    may.amount = "4000"
    do {
      _ = try Billing.input(desk, [april, april])
      preconditionFailure()
    } catch is API.Issue {}
    let unknown = try await Billing.input(desk, [april]).preview()
    precondition(unknown.Schedule.Lines![0].Review)
    if CommandLine.arguments.contains("--risk") {
      let saved = try await save(unknown)
      let current = try await Cash.load()
      guard let risk = current.CardRisk else { preconditionFailure() }
      precondition(risk.Amount == 6100 && risk.Charges.count == 1)
      precondition(risk.Charges[0].Payment == "2032-04-17")
      precondition(risk.Planned.Total == current.PlannedFunding.Total + 6100)
      precondition(risk.Planned.First == risk.Planned.Deadlines?.first?.Date)
      let response = try await BudgetChat().ask("4月18日のデモの請求の内訳は？")
      guard let reply = response.last, let source = reply.Sources?.first else {
        preconditionFailure()
      }
      precondition(source.Title == "カード請求の内訳" && source.Scope == "デモ ・ 2032-04-18")
      precondition(source.Detail.contains("7200円（確定）") && source.Detail.contains("6100円"))
      precondition(reply.Text.contains("見本定期は6100円が未確認") && reply.Proposals?.isEmpty != false)
      let focus = CardMonth(Card: "デモ", Month: "2032-04")
      precondition(risk.scopes == [focus])
      let held = try await FundingPreview.preview(
        current, TransferDraft.date("2032-04-15"), [], [], separateCards: true, scope: focus,
        trial: "81000")
      precondition(held.HeldTrial == 81000 && held.PendingAmount == 6100)
      let distinct = try await held.confirmDistinct()
      precondition(
        distinct.PendingScope == focus && distinct.PendingAmount == 6100
          && distinct.DistinctTrial == true)
      let scoped = try await BudgetChat().ask("4月引落のデモの未確認分を別払いにすると副業はいくら必要？")
      precondition(scoped.last?.Funding?.first?.PendingScope == focus)
      let move = TransferDraft(
        budgetID: "home", amount: "8500", fee: "120", payment: TransferDraft.date("2032-04-20")!)
      let result = try await FundingPreview.preview(
        current, TransferDraft.date("2032-04-15"), [move], [], excludeAll: true, separateCards: true
      )
      precondition(
        result.PendingCount == 1 && result.PendingAmount == 6100 && result.ExcludedCount == 5)
      precondition(
        result.Proposed.Total == 409120 && result.Current.BeforeAvailable == 5200
          && result.Proposed.BeforeAvailable == 0)
      let fresh = try await Cash.load()
      precondition(
        fresh.Version == saved.Version && current.PlannedFunding.Total == fresh.PlannedFunding.Total
      )
      return
    }
    try await FactInput.discard(id: unknown.ID)
    april.included[key] = "7300"
    do {
      _ = try Billing.input(desk, [april])
      preconditionFailure()
    } catch is API.Issue {}
    april.included[key] = "4100"
    may.included[key] = "2000"
    let split = try await Billing.input(desk, [april, may]).preview()
    precondition(split.BillDifferences?.count == 2 && split.Schedule.Lines![0].Remaining == 0)
    let payments = split.InvoicePayments![key]!
    precondition(payments.map(\.Payment) == ["2032-04-18", "2032-05-18"])
    precondition(payments.map(\.Amount) == [4100, 2000])
    precondition(payments.map(\.Confirmed) == [true, false])
    let saved = try await save(split)
    let closing = initial.Planned.Days.last!.Closing
    precondition(saved.Current.Forecast.Days!.last!.Closing == closing - 11200)
    let chat = try await BudgetChat().ask("4月18日から5月18日までのデモの請求の内訳は？")
    guard let reply = chat.last else { preconditionFailure() }
    precondition(reply.Text.contains("見本定期は4100円を含みます") && reply.Text.contains("見本定期は2000円を含みます"))
    precondition(reply.Text.contains("4000円（見込み）") && !reply.Text.contains("未確認"))
    let next: Billing.Desk = try await API.request("schedule")
    let incoming = Billing.Draft(card: "デモ", payment: "2032-04-22", total: 6400, desk: next)
    precondition(
      incoming.original == "bill/デモ/2032-04" && incoming.included[key] == "4100"
        && incoming.confirmed)
    let trial = try await Billing.input(next, [incoming]).preview()
    precondition(
      trial.BillDifferences?.first?.Delta == -800 && trial.Schedule.Lines?.first?.Remaining == 0)
    try await FactInput.discard(id: trial.ID)
    let old = next.bill("bill/デモ/2032-04")!
    var edit = Billing.Draft(old, date: "")
    edit.amount = "6400"
    edit.date = "2032-04-22"
    let change = try await Billing.input(next, [edit]).preview()
    precondition(change.BillDifferences![0].Delta == -800)
    let before = change.Before.Forecast.Days!
    let after = change.After.Forecast.Days!
    for (a, b) in zip(before, after) {
      let want = a.Date < "2032-04-18" ? 0 : a.Date < "2032-04-22" ? 7200 : 800
      precondition(b.Closing - a.Closing == want)
    }
    let revised = try await save(change)
    let changedDesk: Billing.Desk = try await API.request("schedule")
    let history = changedDesk.BillHistory!["bill/デモ/2032-04"]!
    precondition(history.summary(6400) == "前回 2032-04-18　7,200円（確定）\n前回比 -800円")
    precondition(changedDesk.BillHistory!["bill/デモ/2032-05"]!.First)
    let changedCash = try await Cash.load()
    let changedInvoice = changedCash.Entries.compactMap(\.Invoice).first { $0.Payment == "2032-04-22" }!
    precondition(changedInvoice.Previous?.summary(changedInvoice.Total) == history.summary(6400))
    let updatedBill = try await BudgetChat().ask("4月のデモの請求の前回比は？")
    precondition(updatedBill.last!.Text.contains("前回比 -800円"))
    precondition(updatedBill.last?.SpendingChoices?.contains("翌月は？") == true)
    let nextBill = try await updatedBill.ask("翌月は？")
    precondition(nextBill.last?.LocalPreview == true && nextBill.last!.Text.contains("初回登録"))
    let nextChange = try await nextBill.ask("では前月比は？")
    precondition(nextChange.last?.LocalPreview == true && nextChange.last!.Text.contains("前月比 -2400円"))
    let monthComparison = try await BudgetChat().ask("5月のデモの請求の前月比は？")
    precondition(monthComparison.last!.Text.contains("前月比 -2400円"))
    do {
      _ = try await Billing.input(next, [edit]).preview()
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.conflict) }
    let csv = try await Statement.parse(
      revised.Version, Statement.example + "\nbank,見本銀行,card,2032-06-11,-9800,カード,confirmed,false")
    let r = try await csv.preview([3], distinct: [])
    _ = try await FactInput.confirm(
      .init(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString))
    let latest: Billing.Desk = try await API.request("schedule")
    var june = Billing.Draft(nil, date: "2032-06-11")
    june.amount = "9800"
    june.name = "デモ"
    var input = try Billing.input(latest, [june])
    let check = try await input.preview()
    precondition(check.ID.isEmpty && check.Pairs?.count == 1)
    input.Decisions = [check.Pairs![0].decision("same")]
    let linked = try await input.preview()
    precondition(
      linked.After.Forecast.Days!.last!.Closing == linked.Before.Forecast.Days!.last!.Closing)
    let paid = try await save(linked)
    struct Item: Encodable {
      let ID = "book", BudgetID = "home", Use = "2032-04-04", Method = "card",
        PaymentID = "purchase/book", Label = "見本"
      let Amount = 2360
    }
    struct Detail: Encodable {
      let Purchase = Item()
      let PaymentDate = "2032-07-16"
    }
    struct Intake: Encodable {
      let Version: String
      let Purchase = Detail()
    }
    let order: FactInput.Review = try await API.request(
      "facts/review", body: JSONEncoder().encode(Intake(Version: paid.Version)))
    _ = try await FactInput.confirm(
      .init(ID: order.ID, Version: order.Version, OperationID: UUID().uuidString))
    let fresh: Billing.Desk = try await API.request("schedule")
    var july = Billing.Draft(nil, date: "2032-07-19")
    july.name = "デモ"
    july.amount = "2360"
    var request = try Billing.input(fresh, [july])
    let pending = try await request.preview()
    precondition(pending.ID.isEmpty && pending.Unresolved?.first?.ID == "book")
    request.Assignments = [Billing.Assignment(PurchaseID: "book", Target: request.Bills[0].id)]
    let assigned = try await request.preview()
    precondition(assigned.Assigned?.count == 1 && assigned.Changes?.count == 2)
    precondition(
      assigned.Before.Forecast.Days!.last!.Closing == assigned.After.Forecast.Days!.last!.Closing)
    _ = try await save(assigned)
    let current: Billing.Desk = try await API.request("schedule")
    var aug = Billing.Draft(nil, date: "2032-08-19")
    aug.name = "デモ"
    aug.amount = "1300"
    _ = try await save(Billing.input(current, [aug]).preview())
    let ready: Billing.Desk = try await API.request("schedule")
    let purchase = ready.CardPurchases!.first { $0.ID == "book" }!
    let targets = ready.destinations(purchase)
    precondition(targets.count == 1 && targets[0].Payment == aug.date)
    let move = Billing.Postponement(PurchaseID: purchase.ID, From: purchase.PaymentID, To: targets[0].id, Fee: 20)
    let delayed = try await Billing.Input(Postpone: move, Version: ready.Version, Bills: []).preview()
    precondition(delayed.Postponed?.Fee == 20 && delayed.BillDifferences?.count == 2)
    let impact = delayed.Postponed!.Impact!
    precondition(!impact.Matched && impact.Through == "2032-09-14")
    precondition(impact.Planned.Proposed.Total == delayed.After.Funding!.Total)
    precondition(impact.Planned.Current.FirstDeadline == delayed.Before.Funding!.FirstDeadline)
    precondition(impact.Planned.WithoutFee != nil && impact.Required.WithoutFee != nil)
    _ = try await save(delayed)
    let last: Billing.Desk = try await API.request("schedule")
    precondition(last.bill(purchase.PaymentID)?.Amount == 0 && last.bill(move.To)?.Amount == 3680)
    print("Billing checks passed")
  }
}
