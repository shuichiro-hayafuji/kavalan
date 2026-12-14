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
    let Key, Category, Use, Payment, Card: String
    let Yen, Covered, Remaining: Int
    let Review: Bool
  }
  struct Purchase: Decodable {
    let ID, Label, Use, Payment: String
    let Amount: Int
  }
  struct Assignment: Encodable {
    let PurchaseID, Target: String
  }
  struct Desk: Decodable {
    let Version: String
    let Bills: [Bill]?
    let Lines: [Line]?
    func bill(_ key: String) -> Bill? { Bills?.first { $0.id == key } }
  }
  struct Change: Decodable {
    let ID: String
    let Before, After: FactInput.Event?
  }
  struct Difference: Decodable {
    let Before: Bill?
    let After: Bill
    let Delta: Int
  }
  struct Review: Decodable {
    let ID, Version: String
    let Changes: [Change]?
    let BillDifferences: [Difference]?
    let Assigned, Unresolved: [Purchase]?
    let Pairs: [FactInput.Pair]?
    let Schedule: DeskView
    let Before, After: FactInput.Scenario
    struct DeskView: Decodable { let Lines: [Line]? }
  }
  struct Input: Encodable {
    let Version: String
    let Bills: [Bill]
    var Assignments: [Assignment] = []
    var Decisions: [FactInput.Decision] = []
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
