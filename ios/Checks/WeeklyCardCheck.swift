#if KAVALAN_SWIFT_CHECK
  import Foundation

  @main struct WeeklyCardCheck {
    typealias Invoice = WeeklyStatement.CardInvoice
    static func open(_ url: URL, _ version: String) async throws -> Invoice {
      let result = try await WeeklyStatement.open(url, version: version)
      guard let invoice = result.Invoice, result.Batch == nil,
        invoice.StatementKey?.isEmpty == false
      else {
        preconditionFailure("請求候補がありません")
      }
      precondition(invoice.Card == "shared" && invoice.Payment == "2032-04-10")
      return invoice
    }

    static func apply(_ invoice: Invoice, _ cash: Cash, excluding other: String? = nil) async throws
      -> Cash
    {
      let desk: Billing.Desk = try await API.request("schedule")
      precondition(desk.Version == cash.Version && invoice.LastImport == nil)
      guard let target = invoice.Targets.first(where: { $0.New }) else {
        preconditionFailure("新規カードなし")
      }
      if let other { precondition(!invoice.Targets.contains { $0.Card == other }) }
      let draft = Billing.Draft(
        card: target.Card, payment: invoice.Payment, total: invoice.Amount, desk: desk)
      var input = try Billing.input(desk, [draft])
      input.StatementKey = invoice.StatementKey
      input.InvoiceSource = .init(
        Service: invoice.Service, Alias: invoice.Card, Payment: invoice.Payment)
      let review = try await input.preview()
      precondition(review.BillDifferences?.first?.After.Amount == invoice.Amount)
      let unchanged = try await Cash.load()
      precondition(unchanged.Version == cash.Version)
      let token = FactInput.Token(
        ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
      let saved = try await FactInput.confirm(token)
      let retry = try await FactInput.confirm(token)
      let after = try await Cash.load()
      precondition(after.Version == saved.Version && retry.Version == saved.Version)
      for (before, updated) in [(cash.Required, after.Required), (cash.Planned, after.Planned)] {
        precondition(
          before.Days.count == updated.Days.count
            && before.Days.contains { $0.Date == invoice.Payment })
        for (a, b) in zip(before.Days, updated.Days) {
          precondition(
            a.Date == b.Date
              && b.Closing == a.Closing - (a.Date < invoice.Payment ? 0 : invoice.Amount))
        }
      }
      let entries = after.Entries.filter { $0.Invoice?.Card == target.Card }
      precondition(
        entries.count == 1 && entries[0].Yen == -invoice.Amount
          && entries[0].Date == invoice.Payment)
      precondition((entries[0].Invoice?.PendingPayment ?? 0) == (invoice.PendingPayment ?? 0))
      return after
    }

    static func reconcile(_ url: URL, _ cash: Cash) async throws {
      let file = try await WeeklyStatement.open(url, version: cash.Version)
      guard let bank = file.Batch, bank.Rows.count == 2 else { preconditionFailure("引落候補なし") }
      let match = try await bank.preview([0, 1], distinct: [])
      guard let pairs = match.Pairs, pairs.count == 2, match.ID.isEmpty,
        pairs.allSatisfy({ $0.CanLink })
      else {
        preconditionFailure("カードごとに引落の確認が必要です")
      }
      let review = try await bank.preview(
        [0, 1], distinct: [], decisions: pairs.map { $0.decision("same") })
      let saved = try await FactInput.confirm(
        .init(ID: review.ID, Version: review.Version, OperationID: UUID().uuidString))
      let linked = try await Cash.load()
      precondition(saved.Count == 2 && linked.Version == saved.Version)
      precondition(linked.Required.Days.map(\.Closing) == cash.Required.Days.map(\.Closing))
      precondition(linked.Planned.Days.map(\.Closing) == cash.Planned.Days.map(\.Closing))
      let invoices = linked.Entries.compactMap { $0.Invoice }
      precondition(invoices.first { $0.Total == 144 }?.PendingPayment == 1)
      precondition(invoices.first { $0.Total == 127 }?.PendingPayment == nil)
      precondition(
        invoices.map(\.Total).sorted() == [127, 144] && Set(invoices.map(\.Card)).count == 2)
      let again = try await WeeklyStatement.open(url, version: linked.Version)
      precondition(again.Batch?.Rows.map(\.Status) == ["registered", "registered"])
    }
    static func main() async throws {
      let urls = CommandLine.arguments.dropFirst(2).map { URL(fileURLWithPath: $0) }
      precondition(urls.count == 4)
      let initial = try await Cash.load()
      let unverified = try await open(urls[0], initial.Version)
      precondition(
        !unverified.ScreenVerified && unverified.SkipYen == 0 && unverified.SkipCount == 0
          && unverified.Amount == 144 && unverified.PendingPayment == 1 && unverified.Changed == 1)
      let jcb = try await open(urls[1], initial.Version)
      precondition(
        jcb.Service == "myjcb" && jcb.ScreenVerified && jcb.SkipCount == 1 && jcb.SkipYen == 40)
      precondition(
        jcb.Amount == 144 && jcb.Count == 3 && jcb.Changed == 1 && jcb.MissingUse == 1
          && jcb.MissingAmount == 1 && jcb.PendingPayment == 1)
      let first = try await apply(jcb, initial)
      let amex = try await open(urls[2], first.Version)
      precondition(
        amex.Service == "amex" && amex.Amount == 127 && amex.Count == 4 && amex.Refunds == 1
          && amex.PriorPayments == 1)
      let second = try await apply(amex, first, excluding: jcb.Card)
      let desk: Billing.Desk = try await API.request("schedule")
      precondition(desk.Bills?.count == 2)
      for (url, amount) in [(urls[1], 144), (urls[2], 127)] {
        let again = try await open(url, second.Version)
        precondition(
          again.LastImport?.Selected == 1 && again.Targets.count == 1
            && again.Targets[0].ExistingMonth)
        precondition(desk.Bills?.first { $0.Card == again.Preferred }?.Amount == amount)
      }
      try await reconcile(urls[3], second)
    }
  }
#endif
