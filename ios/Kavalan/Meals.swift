import Foundation

struct FoodItem: Codable {
  let ID, Name, Unit: String
  let Units: Int
  let Kcal: Int?
}
struct FoodLot: Codable {
  let ID, PhotoID, PurchaseID, Bought, Clock: String
  let Items: [FoodItem]
  let Prices: [String: Int]?
}
struct Serving: Codable {
  let ID, ItemID, Date, Slot: String
  let Units: Int
  let Skipped: Bool
}
struct Nutrition: Decodable {
  let Known, Partial: Bool
  let Kcal: Int
  let Date: String
  let Meals: [Serving]
  let Missing: [String]?
  var label: String {
    guard Known else { return Meals.isEmpty ? "食事は未記録" : "摂取量は未確認" }
    return String(Kcal) + " kcal" + (Partial ? "（記録した分のみ）" : "")
  }
}
struct MealWeek: Decodable {
  let Version, Start, End: String
  let Known, Partial: Bool
  let Kcal: Int
  let Days: [Nutrition]
  let Lots: [FoodLot]?
  let Remaining, Estimates: [String: Int]
  var stock: [FoodItem] { (Lots ?? []).flatMap(\.Items).filter { (Remaining[$0.ID] ?? 0) > 0 } }
  func lot(for item: String) -> FoodLot? { Lots?.first { $0.Items.contains { $0.ID == item } } }
}
struct Basket: Decodable {
  struct Budget: Decodable {
    let ID, Category, Start, End: String
    let Limit, Spent: Int
  }
  struct Purchase: Codable {
    let ID, Use, Label, BudgetID, Method, PaymentID: String
    let Amount: Int
  }
  let Version: String
  let Budgets: [Budget]
  let Purchases: [Purchase]?
}
struct MealRequest: Encodable {
  struct Change: Encodable {
    let Lot: FoodLot?
    let Meals: [Serving]
  }
  struct Payment: Encodable {
    let Purchase: Basket.Purchase
    let PaymentDate: String
    let Distinct: Bool
  }
  struct Answer: Encodable { let CSV, Scheduled, Choice: String }
  let Version: String
  let Food: Change
  let Purchase: Payment?
  var Decisions: [Answer] = []
}
struct MealReview: Decodable {
  struct Line: Decodable {
    let ID, Category, Date: String
    let Yen: Int?
  }
  struct Pair: Decodable {
    let CSV, Scheduled: Line
    let CanLink: Bool
  }
  let Version, ID: String
  let Pairs: [Pair]?
}
struct Confirmation: Encodable { let ID, Version, OperationID: String }
struct Ack: Decodable {}
extension API {
  static func mealRequest<T: Decodable>(_ path: String, body: Data? = nil) async throws -> T {
    guard let url = URL(string: origin + "/v1/" + path), url.host == "127.0.0.1" else {
      throw Issue("接続先を確認してください。")
    }
    var request = URLRequest(url: url)
    if let body {
      request.httpMethod = "POST"
      request.httpBody = body
      request.setValue(origin, forHTTPHeaderField: "Origin")
      request.setValue("application/json", forHTTPHeaderField: "Content-Type")
    }
    let (data, response) = try await URLSession.shared.data(for: request)
    switch (response as? HTTPURLResponse)?.statusCode {
    case 200: return try JSONDecoder().decode(T.self, from: data)
    case 409: throw Issue("記録が更新されました。閉じて最新の内容を確認してください。")
    case 422:
      if path == "health/estimate" { throw Issue("試算対象外です。身長と直近7日の測定を確認してください。") }
      if path == "day" { throw Issue("目標と範囲を確認してください。") }
      throw Issue("食事区分の重複、残量、購入日や引落日を確認してください。")
    default: throw URLError(.badServerResponse)
    }
  }
}

struct FoodDraft: Identifiable {
  let id = UUID().uuidString
  var name = "", unit = "個", quantity = "1", eat = "1", kcal = "", price = ""
  static func amount(_ text: String) -> Int? {
    let s = text.replacingOccurrences(of: ",", with: ".")
    guard s.wholeMatch(of: /[0-9]{1,6}(\.[0-9]{1,3})?/) != nil, let n = Double(s), n <= 100000
    else { return nil }
    return Int((n * 1000).rounded())
  }
  var item: FoodItem? {
    guard !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, !unit.isEmpty,
      let units = Self.amount(quantity), units > 0, let eaten = Self.amount(eat), eaten <= units,
      kcal.isEmpty || (0...100000).contains(Int(kcal) ?? -1),
      price.isEmpty || (0...999_999_999).contains(Int(price) ?? -1)
    else { return nil }
    return FoodItem(ID: id, Name: name, Unit: unit, Units: units, Kcal: Int(kcal))
  }
}
enum MealSource: String, CaseIterable {
  case new = "新しい食事・購入"
  case stock = "購入済みの食品"
  case skip = "食べなかった"
}
struct MealDraft {
  let id = UUID().uuidString
  var source = MealSource.new
  var items = [FoodDraft()]
  var bought: Date
  var eaten: Date
  var clock = "", slot = "昼", total = "", stockID = "", portion = "1", existing = ""
  var card = false, distinct = false
  var payment: Date?
  var photoID = ""
  init(date: Date, photoID: String = "") {
    bought = date
    eaten = date
    self.photoID = photoID
  }
  mutating func fill(_ r: ReceiptReading, estimates: [String: Int]) {
    if let date = r.date {
      let f = DateFormatter()
      f.locale = Locale(identifier: "en_US_POSIX")
      f.dateFormat = "yyyy-MM-dd"
      if let parsed = f.date(from: date) { bought = parsed }
    }
    clock = r.clock ?? ""
    total = r.total.map(String.init) ?? ""
    if !r.items.isEmpty {
      items = r.items.map { line in
        FoodDraft(
          name: line.name, eat: "0", kcal: estimates[line.name].map(String.init) ?? "",
          price: String(line.price))
      }
    }
  }
  func matches(_ basket: Basket, _ week: MealWeek) -> [Basket.Purchase] {
    let linked = Set((week.Lots ?? []).map(\.PurchaseID))
    return (basket.Purchases ?? []).filter {
      $0.Use == stamp(bought) && $0.Amount == Int(total) && (!linked.contains($0.ID))
    }
  }
  func build(_ week: MealWeek, _ basket: Basket) throws -> MealRequest {
    guard week.Version == basket.Version else { throw API.Issue("記録が更新されました。開き直してください。") }
    func meal(_ item: String, _ units: Int) -> Serving {
      Serving(
        ID: UUID().uuidString, ItemID: item, Date: stamp(eaten), Slot: slot, Units: units,
        Skipped: source == .skip)
    }
    var lot: FoodLot?
    var meals = [Serving]()
    var purchase: MealRequest.Payment?
    switch source {
    case .skip: meals = [meal("", 0)]
    case .stock:
      guard let n = FoodDraft.amount(portion), n > 0, n <= week.Remaining[stockID] ?? 0,
        let prior = week.lot(for: stockID), stamp(eaten) >= prior.Bought
      else { throw API.Issue("購入日と残量を確認してください。") }
      meals = [meal(stockID, n)]
    case .new:
      guard !items.isEmpty, items.count <= 100,
        clock.isEmpty || clock.wholeMatch(of: /([01][0-9]|2[0-3]):[0-5][0-9]/) != nil
      else { throw API.Issue("品目と購入時刻を確認してください。") }
      var foods = [FoodItem]()
      var prices = [String: Int]()
      for d in items {
        guard let f = d.item, let n = FoodDraft.amount(d.eat) else {
          throw API.Issue("品目名、金額、量と概算kcalを確認してください。")
        }
        foods.append(f)
        prices[f.ID] = Int(d.price)
        if n > 0 {
          guard stamp(eaten) >= stamp(bought) else { throw API.Issue("購入日以後の食事を指定してください。") }
          meals.append(meal(f.ID, n))
        }
      }
      var purchaseID = ""
      if !total.isEmpty {
        guard let value = Int(total), value > 0, value <= 999_999_999 else {
          throw API.Issue("支払合計は正の円整数で入力してください。")
        }
        let options = matches(basket, week)
        if !existing.isEmpty, options.contains(where: { $0.ID == existing }) {
          purchaseID = existing
        } else {
          guard options.isEmpty || distinct else { throw API.Issue("同じ日の同額の購入を確認してください。") }
          guard
            let budget = basket.Budgets.first(where: {
              $0.Category == "食費" && $0.Start <= stamp(bought) && $0.End >= stamp(bought)
            })
          else { throw API.Issue("デモの支出は2032年3月15日〜9月14日の購入に対応します。食事だけなら合計を空欄にしてください。") }
          if card && (payment.map(stamp) ?? "") < stamp(bought) {
            throw API.Issue("カードの引落日を選んでください。")
          }
          purchaseID = id
          let p = Basket.Purchase(
            ID: id, Use: stamp(bought), Label: "食費", BudgetID: budget.ID,
            Method: card ? "card" : "debit", PaymentID: "purchase/" + id, Amount: value)
          purchase = MealRequest.Payment(
            Purchase: p, PaymentDate: card ? payment.map(stamp) ?? "" : "", Distinct: distinct)
        }
      }
      lot = FoodLot(
        ID: id, PhotoID: photoID, PurchaseID: purchaseID, Bought: stamp(bought), Clock: clock,
        Items: foods, Prices: prices)
    }
    return MealRequest(
      Version: week.Version, Food: MealRequest.Change(Lot: lot, Meals: meals), Purchase: purchase)
  }
}
