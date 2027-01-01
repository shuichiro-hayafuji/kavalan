import Foundation

struct PurchaseBook: Decodable {
  typealias Record = Basket.Purchase
  typealias Budget = Basket.Budget
  struct CardActivity: Decodable {
    struct Item: Decodable {
      let ID, Label, Use, Payment, Confidence: String
      let Amount: Int
      var detail: String {
        Use + " 利用 → " + Payment + " 引落" + (Confidence == "confirmed" ? "（確定）" : "（見込み）")
      }
    }
    let Used, Due, Later, Earlier: Int
    let Items: [Item]
  }
  let ForecastStart: String
  struct Period: Decodable {
    let Cards: CardActivity?
    let Start, End: String
    let Income, Purchases, Net: Int
    let IncomeCount, PurchaseCount: Int
    var recordedNet: Int? { PurchaseCount > 0 ? Net : nil }
    var label: String { Start + " 〜 " + End }
    func contains(_ date: String) -> Bool { Start <= date && date <= End }
  }
  typealias Allocation = Basket.Allocation
  let Capacity: [String: Allocation]?
  let Linked: [String: String]?
  let Version: String
  let Periods: [Period]
  let Budgets: [Budget]?
  let Purchases: [Record]?
  let BillOptions: [Basket.Bill]?
  func matchedBill(_ source: String) -> Basket.Bill? {
    BillOptions?.first { Linked?[$0.ID] == source }
  }
  func paymentKey(_ source: String) -> String {
    matchedBill(source)?.ID ?? source
  }
  let BillDates: [String]?
  let Payments: [FactInput.Event]?
  let Automatic: [String: FactInput.Event]?
  struct Window: Decodable {
    let Category, Start, End, Text: String
    let Pause: Bool
    var label: String { Start + "〜" + End + "　" + (Pause ? "方針を休止" : Text) }
  }
  let DefaultPolicies: [String: String]?
  let PolicyWindows: [Window]?
  func windows(_ b: Budget) -> [Window] {
    (PolicyWindows ?? []).filter {
      $0.Category == b.Category && $0.Start <= b.End && $0.End >= b.Start
    }
  }
  let Policies: [String: String]?
  static let methods = ["debit": "即時払い", "card": "カード", "charge": "チャージ残高", "atm": "現金（ATM）"]
  func budgets(_ period: Period) -> [Budget] {
    (Budgets ?? []).filter { $0.Start <= period.End && $0.End >= period.Start }
  }
  func source(_ id: String) -> FactInput.Event? {
    if let csv = Linked?[id] { return Payments?.first { $0.ID == csv } }
    return Automatic?[id] ?? Payments?.first { $0.ID == id }
  }
  func budget(_ id: String) -> Budget? { Budgets?.first { $0.ID == id } }
  struct Change: Encodable {
    let Purchase: Record
    var PaymentDate = ""
    var SeparateBill = false
    var Distinct = false
    var Remove = false
  }
  struct Policy: Encodable {
    let BudgetID, Text: String
    var Scope = "", Start = "", End = ""
    var Pause = false
    var label: String {
      Scope == "window" ? Start + "〜" + End : Scope == "default" ? "全期間共通" : "この予算期間"
    }
  }
  struct Intake: Encodable {
    let Version: String
    var Purchase: Change?
    var Policy: PurchaseBook.Policy?
    var Decisions: [FactInput.Decision] = []
    func preview() async throws -> Review {
      try await API.request("facts/review", body: JSONEncoder().encode(self))
    }
  }
  struct PeriodChange {
    let before, after: Period
    var purchases: String { "購入　" + yen(before.Purchases) + " → " + yen(after.Purchases) }
    var debits: String { "引落　" + yen(before.Cards?.Due ?? 0) + " → " + yen(after.Cards?.Due ?? 0) }
  }
  struct Review: Decodable {
    func affectedPeriods(_ id: String) -> [PeriodChange] {
      guard let before = BeforeLedger, let after = AfterLedger else { return [] }
      let dates = [before, after].flatMap { ledger -> [String] in
        guard let item = ledger.Purchases?.first(where: { $0.ID == id }) else { return [] }
        if item.Method == "card", let day = ledger.source(item.PaymentID)?.Date { return [item.Use, day] }
        return [item.Use]
      }
      return after.Periods.compactMap { p in
        guard dates.contains(where: p.contains), let old = before.Periods.first(where: { $0.Start == p.Start }) else { return nil }
        return PeriodChange(before: old, after: p)
      }
    }
    let ID, Version, BeforePolicy, AfterPolicy: String
    let Before, After: FactInput.Scenario
    let Pairs: [FactInput.Pair]?
    let BeforeLedger, AfterLedger: PurchaseBook?
  }
  struct Draft {
    let original: Record?
    let id: String
    var use, label, amount, budget, method, payment, date: String
    var separate = false
    var distinct = false
    init(_ book: PurchaseBook, period: Period, record: Record? = nil) {
      original = record
      id = record?.ID ?? UUID().uuidString
      use = record?.Use ?? period.Start
      label = record?.Label ?? ""
      amount = record.map { String($0.Amount) } ?? ""
      budget = record?.BudgetID ?? book.budgets(period).first?.ID ?? ""
      method = record?.Method ?? "debit"
      let key = record?.PaymentID ?? ""
      payment = key.hasPrefix("purchase/") ? "" : key
      date = book.source(key)?.Date ?? ""
    }
    private var previousCategory: String?
    mutating func changeUse(_ day: String, in book: PurchaseBook) {
      if let selected = book.budget(budget) { previousCategory = selected.Category }
      use = day
      let matches = (book.Budgets ?? []).filter {
        day.count == 10 && $0.Category == previousCategory && $0.Start <= day && day <= $0.End
      }
      budget = matches.count == 1 ? matches[0].ID : ""
      separate = false
      distinct = false
    }
    func allocation(_ book: PurchaseBook, _ key: String) -> Allocation? {
      let source = book.Linked?[key] ?? key
      guard let base = book.Capacity?[source] else { return nil }
      var returned = 0
      if let old = original, (book.Linked?[old.PaymentID] ?? old.PaymentID) == source {
        returned = old.Amount
      }
      let other = base.Assigned - returned
      return Allocation(Assigned: other, Remaining: base.Remaining + returned,
                        Method: base.Bill || other > 0 ? base.Method : "", Bill: base.Bill)
    }
    func paymentLabel(_ book: PurchaseBook, _ f: FactInput.Event) -> String {
      let title = book.matchedBill(f.ID).map { $0.Card + " 請求（照合済み） ・ " } ?? ""
      guard let a = allocation(book, f.ID) else { return title + f.label }
      return title + f.label + " ・ 上限 " + yen(a.Remaining)
    }
    func eligible(_ book: PurchaseBook) -> [FactInput.Event] {
      (book.Payments ?? []).filter { f in
        if let a = allocation(book, f.ID), !a.Method.isEmpty && a.Method != method { return false }
        if f.ID.hasPrefix("bill/") && method != "card" { return false }
        switch method {
        case "debit": return f.Date == use
        case "card": return f.Date >= use
        default: return f.Date <= use
        }
      }
    }
    func hasBill(_ book: PurchaseBook) -> Bool {
      payment.isEmpty && method == "card" && date.count == 10
        && (book.BillDates ?? []).contains { $0 >= use && $0.prefix(7) == date.prefix(7) }
    }
    func same(_ book: PurchaseBook) -> Bool {
      guard let value = Int(amount), value > 0 else { return false }
      if (book.Purchases ?? []).contains(where: {
        $0.ID != id && $0.Use == use && $0.Amount == value
      }) {
        return true
      }
      let day = method == "card" ? date : use
      return payment.isEmpty
        && ((book.Payments ?? []) + Array((book.Automatic ?? [:]).values)).contains {
          !$0.ID.hasPrefix("csv/") && $0.ID != "purchase/" + id && $0.Date == day
            && $0.Yen == -value
        }
    }
    func request(_ book: PurchaseBook, remove: Bool = false) throws -> Intake {
      if remove, let original {
        return Intake(Version: book.Version, Purchase: Change(Purchase: original, Remove: true))
      }
      guard let b = book.budget(budget), b.Start <= use, use <= b.End, use.count == 10 else {
        throw API.Issue("購入日に合う費目を選んでください。")
      }
      guard !label.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, let n = Int(amount),
        (1...999_999_999).contains(n)
      else { throw API.Issue("品名と1〜999999999円の整数を入力してください。") }
      if payment.isEmpty {
        guard method == "card" || method == "debit" else {
          throw API.Issue("購入日以前のチャージまたはATM出金を選んでください。")
        }
        if method == "card" && (date.count != 10 || date < use) {
          throw API.Issue("購入日以降の引落日を入力してください。")
        }
      } else if !eligible(book).contains(where: { $0.ID == (book.Linked?[payment] ?? payment) }) {
        throw API.Issue("支払方法と日付に合う出金を選んでください。")
      }
      if !payment.isEmpty, let a = allocation(book, payment), n > a.Remaining {
        throw API.Issue("この出金に割り当てられるのは" + yen(a.Remaining) + "までです。")
      }
      if hasBill(book) && !separate { throw API.Issue("同月の請求に含まれていないか確認してください。") }
      if same(book) && !distinct { throw API.Issue("同日同額の購入・出金を確認してください。") }
      let item = Record(
        ID: id, Use: use, Label: label, BudgetID: budget, Method: method,
        PaymentID: payment.isEmpty ? "purchase/" + id : payment, Amount: n)
      return Intake(
        Version: book.Version,
        Purchase: Change(
          Purchase: item, PaymentDate: method == "card" && payment.isEmpty ? date : "",
          SeparateBill: hasBill(book) && separate, Distinct: same(book) && distinct))
    }
  }
}
