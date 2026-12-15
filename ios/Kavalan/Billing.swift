import Foundation

enum Billing {
  struct Bill: Codable, Identifiable {
    var Card, Payment: String
    var Amount: Int
    var Confirmed: Bool
    var Included: [String: Int]?
    var id: String { "bill/" + Card + "/" + String(Payment.prefix(7)) }
    var label: String {
      Card + " ・ " + Payment + "　" + yen(Amount) + (Confirmed ? "（確定）" : "（見込み）")
    }
  }
  struct Line: Decodable {
    struct IncludedPayment: Decodable {
      let Payment: String
      let Amount: Int
      let Confirmed: Bool
    }
    let Invoices: [IncludedPayment]?
    let Key, Category, Use, Payment, Card: String
    let Yen, Covered, Remaining: Int
    let Review: Bool
  }
  struct Purchase: Decodable {
    let ID, Label, Use, Payment, PaymentID: String
    let Amount: Int
  }
  struct Postponement: Encodable {
    let PurchaseID, From, To: String
    let Fee: Int
  }
  struct Comparison: Decodable {
    let Current, Proposed: BudgetChat.Impact.Coverage
    let Relief: [FundingPreview.Relief]?
    let FirstIncrease: FundingIncrease?
    let WithoutFee: BudgetChat.Impact.Coverage?
    let DebitFirstGap: Int
    var first: String {
      if Current.deadline == Proposed.deadline {
        return Current.FirstDeadline.isEmpty ? "期間内の不足なし" : "最初の不足日は " + Current.deadline + " のままです。"
      }
      return "最初の不足日　" + Current.deadline + " → " + Proposed.deadline
    }
  }
  struct Timing: Decodable {
    let Through: String
    let Matched: Bool
    let Planned, Required: Comparison
  }
  struct Shift: Decodable {
    let Impact: Timing?
    let Label, Use, Before, After: String
    let Amount, Fee: Int
  }
  struct Assignment: Encodable {
    let PurchaseID, Target: String
  }
  struct Bundle: Decodable {
    struct Member: Decodable {
      let Rule, Original, Category, Last: String
      let Registered: Int?
      let Reused: Bool
    }
    struct Month: Decodable {
      let Month: String
      let Total: Int
      let Delta: Int?
      let Lines: [Line]?
    }
    let ID, Name: String
    let Original: Int?
    let Members: [Member]
    let Months: [Month]?
  }
  struct Desk: Decodable {
    let BillHistory: [String: BillRevision]?
    let CardPurchases: [Purchase]?
    let MovableBills: [String]?
    func destinations(_ p: Purchase) -> [Bill] {
      let keys = Set(MovableBills ?? [])
      guard keys.contains(p.PaymentID), let from = bill(p.PaymentID) else { return [] }
      return (Bills ?? []).filter {
        keys.contains($0.id) && $0.Card == from.Card && $0.Payment > from.Payment
      }.sorted { $0.Payment < $1.Payment }
    }
    let Bundles: [Bundle]?
    let Version: String
    let Rules: [Rule]?
    let Bills: [Bill]?
    let Lines: [Line]?
    func bill(_ key: String) -> Bill? { Bills?.first { $0.id == key } }
  }
  struct Change: Decodable {
    let ID: String
    let Before, After: FactInput.Event?
  }
  struct Difference: Decodable {
    let ReleasedFee: Int?
    let Before: Bill?
    let After: Bill
    let Delta: Int
  }
  struct SingleDifference: Decodable { let Before, After: Line }
  struct SinglePayment: Encodable {
    let Key, Payment: String
    let Amount: Int
  }
  struct BundleLink: Decodable, Hashable {
    let Part, Rule, Label: String
  }
  struct BundleOverlap: Decodable {
    let Options: [BundleLink]?
    let Token: String
    let Reasons: [String]
  }
  struct IncomeOverlap: Decodable {
    struct Entry: Decodable {
      let Yen: Int
      let Confirmed, Included, Linked: Bool
    }
    let Token, Date, Category, Month, Choice: String
    let Yen: Int
    let Existing: [Entry]
    let CanSkip: Bool
  }
  struct Review: Decodable {
    let Postponed: Shift?
    let IncomeOverlaps: [IncomeOverlap]?
    let Bundles: [Bundle]?
    let Overlap: BundleOverlap?
    let Reused: [BundleLink]?
    let Single: SingleDifference?
    let ID, Version: String
    let Changes: [Change]?
    let InvoicePayments: [String: [Line.IncludedPayment]]?
    let BillDifferences: [Difference]?
    let Assigned, Unresolved: [Purchase]?
    let Pairs: [FactInput.Pair]?
    let MatchedIncome, MatchedDebits: [FactInput.Pair]?
    let Schedule: DeskView
    let Before, After: FactInput.Scenario
    struct DeskView: Decodable { let Lines: [Line]? }
  }
  struct InvoiceSource: Encodable { let Service, Alias, Payment: String }
  struct Input: Encodable {
    var Postpone: Postponement?
    var Single: SinglePayment?
    var StatementKey: String?
    var InvoiceSource: Billing.InvoiceSource?
    let Version: String
    let Bills: [Bill]
    var Rules: [Rule] = []
    var Assignments: [Assignment] = []
    var Decisions: [FactInput.Decision] = []
    var IncomeChoices: [String: String]?
    func preview() async throws -> Review {
      try await API.request("facts/schedule", body: JSONEncoder().encode(self))
    }
  }
  struct Draft: Identifiable {
    let id = UUID()
    let original: String?
    var name, date, amount: String
    var confirmed: Bool
    var included: [String: String]
    init(_ bill: Bill?, date: String) {
      original = bill?.id
      name = bill?.Card ?? ""
      self.date = bill?.Payment ?? date
      amount = bill.map { String($0.Amount) } ?? ""
      confirmed = bill?.Confirmed ?? false
      included = bill?.Included?.mapValues { String($0) } ?? [:]
    }
    init(card: String, payment: String, total: Int, desk: Desk) {
      let bill = Bill(
        Card: card, Payment: payment, Amount: total, Confirmed: true)
      self.init(desk.bill(bill.id), date: payment)
      name = card
      date = payment
      amount = String(total)
      confirmed = true
    }
    func checked(_ desk: Desk) throws -> Bill {
      let card = name.trimmingCharacters(in: .whitespacesAndNewlines)
      guard !card.isEmpty, let n = Int(amount), (0...999_999_999).contains(n), date.count == 10
      else {
        throw API.Issue("カード名と引落日、請求額を確認してください。")
      }
      var bill = Bill(Card: card, Payment: date, Amount: n, Confirmed: confirmed, Included: nil)
      if let original {
        guard original == bill.id else { throw API.Issue("登録済みの請求は同じカード・同じ引落月の範囲で変更してください。") }
      } else if desk.bill(bill.id) != nil {
        throw API.Issue("登録済みの月です。一覧から該当する請求を選んでください。")
      }
      var left = n
      var coverage = [String: Int]()
      for (key, value) in included where !value.isEmpty {
        guard let size = Int(value), size >= 0, size <= left else {
          throw API.Issue("内訳は請求総額の範囲で指定してください。")
        }
        coverage[key] = size
        left -= size
      }
      if !coverage.isEmpty { bill.Included = coverage }
      return bill
    }
  }
  static func input(_ desk: Desk, _ drafts: [Draft]) throws -> Input {
    let bills = try drafts.map { try $0.checked(desk) }
    guard !bills.isEmpty, Set(bills.map(\.id)).count == bills.count else {
      throw API.Issue("同じカードの同じ引落月は1件にまとめてください。")
    }
    return Input(Version: desk.Version, Bills: bills)
  }
}

extension Billing {
  struct Rule: Codable {
    let ID, Category, First, Last, Card: String
    let Every, MonthsLater, PaymentDay, Yen: Int
    let ByMonth: [String: Int]?
    let Exceptions: [String: Adjustment]?
    var label: String { Category + "　" + yen(Yen) + " ・ " + String(Every) + "か月ごと" }
  }
  struct Adjustment: Codable {
    let Skip: Bool
    let Yen: Int?
    let Payment: String
  }
  struct ExceptionDraft: Identifiable {
    let id = UUID()
    var month = "", amount = "", payment = ""
    var skip = false
  }
  struct Recurrence {
    let id: String
    let existing: Bool
    var category, first, last, card, amount: String
    var every, later, day: Int
    var byMonth: [String: String]
    var changes: [ExceptionDraft]
    var singleKey = ""
    var singlePayment = ""
    var singleAmount = ""
    var separate = false
    init(_ rule: Rule?, start: String) {
      id = rule?.ID ?? UUID().uuidString
      existing = rule != nil
      category = rule?.Category ?? ""
      first = rule?.First ?? start
      last = rule?.Last ?? ""
      amount = rule.map { String($0.Yen) } ?? ""
      card = rule?.Card ?? ""
      every = rule?.Every ?? 1
      later = rule?.MonthsLater ?? 1
      day = rule?.PaymentDay ?? 10
      byMonth = rule?.ByMonth?.mapValues { String($0) } ?? [:]
      changes = (rule?.Exceptions ?? [:]).sorted { $0.key < $1.key }.map { key, value in
        ExceptionDraft(
          month: key, amount: value.Yen.map { String($0) } ?? "", payment: value.Payment,
          skip: value.Skip)
      }
    }
    var name: String { category.trimmingCharacters(in: .whitespacesAndNewlines) }
    var source: String { card.trimmingCharacters(in: .whitespacesAndNewlines) }
    func overlaps(_ desk: Desk) -> Bool {
      !existing && !name.isEmpty
        && (desk.Rules ?? []).contains {
          $0.Category == name && ($0.Last.isEmpty || first <= $0.Last)
            && (last.isEmpty || last >= $0.First)
        }
    }
    func input(_ desk: Desk) throws -> Input {
      if !singleKey.isEmpty {
        guard let total = Int(singleAmount), (1...999_999_999).contains(total),
          singlePayment.count == 10
        else {
          throw API.Issue("この回の入出金日と正の総額を確認してください。")
        }
        return Input(
          Single: SinglePayment(Key: singleKey, Payment: singlePayment, Amount: total),
          Version: desk.Version, Bills: [])
      }
      func money(_ text: String) throws -> Int {
        guard let n = Int(text), n != 0, n.magnitude <= 999_999_999, source.isEmpty || n < 0 else {
          throw API.Issue("入金は正、出金は負の整数で入力してください。カード払いは出金のみです。")
        }
        return n
      }
      guard !name.isEmpty, first.count == 10, last.isEmpty || (last.count == 10 && last >= first)
      else {
        throw API.Issue("費目と利用期間を確認してください。")
      }
      guard !overlaps(desk) || separate else { throw API.Issue("同じ費目の予定があります。別の予定か確認してください。") }
      guard source.isEmpty || (1...31).contains(day) else { throw API.Issue("カードの引落日を指定してください。") }
      let monthly = try byMonth.filter { !$0.value.isEmpty }.mapValues(money)
      var exceptions = [String: Adjustment]()
      for c in changes {
        guard c.month.count == 7, exceptions[c.month] == nil else {
          throw API.Issue("例外の利用年月を重複のないYYYY-MM形式で入力してください。")
        }
        guard c.skip || !c.amount.isEmpty || !c.payment.isEmpty else {
          throw API.Issue("今回だけ変える金額か決済日を指定してください。")
        }
        exceptions[c.month] = Adjustment(
          Skip: c.skip, Yen: c.skip || c.amount.isEmpty ? nil : try money(c.amount),
          Payment: c.skip ? "" : c.payment)
      }
      let rule = Rule(
        ID: id, Category: name, First: first, Last: last, Card: source, Every: every,
        MonthsLater: source.isEmpty ? 0 : later, PaymentDay: source.isEmpty ? 0 : day,
        Yen: try money(amount), ByMonth: monthly.isEmpty ? nil : monthly,
        Exceptions: exceptions.isEmpty ? nil : exceptions)
      return Input(Version: desk.Version, Bills: [], Rules: [rule])
    }
  }
}
