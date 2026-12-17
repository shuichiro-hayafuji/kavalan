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
  struct Period: Decodable { let Start, End: String }
  let Periods: [Period]
  let ForecastStart: String
  let Budgets: [Budget]
  struct MealBudget: Decodable {
    let ID, Start, End: String
    let Remaining: Int
  }
  let MealBudgets: [MealBudget]
  func foodBudgets(_ day: String) -> [MealBudget] {
    guard Periods.contains(where: { $0.Start <= day && day <= $0.End }) else { return [] }
    return MealBudgets.filter { $0.Start <= day && day <= $0.End }
  }
  func hint(_ day: String) -> String {
    if let first = Periods.first, let last = Periods.last, day < first.Start || day > last.End {
      return "購入日が家計の対象期間（" + first.Start + " 〜 " + last.End + "）外です。"
    }
    let options = foodBudgets(day)
    if options.count > 1 { return "購入日に食費予算が複数あります。対象を確認できるまで支出は追加できません。" }
    if let b = options.first {
      return "食費予算　" + b.Start + " 〜 " + b.End + " ・ 残り" + String(b.Remaining) + "円"
    }
    if MealBudgets.isEmpty { return "食費予算が未登録です。" }
    return "購入日に対応する食費予算がありません。"
  }
  func outsideForecast(_ day: String) -> Bool {
    !day.isEmpty && (day < ForecastStart || day > (Periods.last?.End ?? ""))
  }
  let Purchases: [Purchase]?
  struct Payment: Decodable { let ID, Category, Date, Confidence: String }
  let Linked: [String: String]?
  let Automatic: [String: Payment]
  let Payments: [Payment]?

  struct Allocation: Decodable {
    let Assigned, Remaining: Int
    let Method: String
    let Bill: Bool
  }
  struct Bill: Decodable {
    let ID, Card, Payment: String
    let Remaining: Int
    let Confirmed: Bool
    var label: String { Card + " " + Payment + (Confirmed ? "（確定）" : "（見込み）") }
  }
  var BillOptions: [Bill]? = nil
  var BillDates: [String]? = nil
  func bills(on day: String) -> [Bill] {
    (BillOptions ?? []).filter { $0.Payment >= day && $0.Remaining > 0 }
  }
  var Capacity: [String: Allocation]? = nil
  func transfers(_ method: String, on day: String) -> [Payment] {
    guard method == "charge" || method == "atm" else { return [] }
    return (Payments ?? []).filter { f in
      guard f.Date <= day, let a = Capacity?[f.ID] else { return false }
      return !a.Bill && a.Remaining > 0 && (a.Method.isEmpty || a.Method == method)
    }
  }

  struct Choice: Identifiable {
    let id, label: String
    let used: Bool
  }

  func choices(use: String, amount: Int?, week: MealWeek) -> [Choice] {
    let used = Set((week.Lots ?? []).map(\.PurchaseID))
    let methods = ["debit": "即時払い", "card": "カード引落", "charge": "チャージ", "atm": "ATM出金"]
    let candidates = (Purchases ?? []).filter {
      $0.Use == use && (amount == nil || $0.Amount == amount)
    }
    return candidates.enumerated().map { index, p in
      let id = Linked?[p.PaymentID] ?? p.PaymentID
      let payment = Automatic[id] ?? Payments?.first { $0.ID == id }
      let budget = Budgets.first { $0.ID == p.BudgetID }?.Category ?? "費目未確認"
      let method = methods[p.Method] ?? "支払方法未確認"
      let detail =
        payment.map {
          $0.Date + " " + $0.Category + ($0.Confidence == "confirmed" ? "（確定）" : "（見込み）")
        } ?? "決済日未確認"
      let title = "候補" + String(index + 1) + "　" + p.Label + " " + String(p.Amount) + "円"
      return Choice(
        id: p.ID, label: [title, budget + " ・ " + method, detail].joined(separator: "\n"),
        used: used.contains(p.ID))
    }
  }
}
struct MealRequest: Encodable {
  struct Link: Encodable {
    let LotID, PreviousID, PurchaseID: String
    let Unlink: Bool
  }
  struct Reference: Encodable {
    let Kind, Source, ID: String
  }
  struct Change: Encodable {
    var Reference: MealRequest.Reference? = nil
    var Link: MealRequest.Link? = nil
    let Lot: FoodLot?
    let Meals: [Serving]
    var Remove: [String]? = nil
  }
  static func removeServing(_ meal: Serving, version: String) -> MealRequest {
    MealRequest(
      Version: version, Food: Change(Lot: nil, Meals: [], Remove: [meal.ID]), Purchase: nil)
  }
  static func correctServing(
    _ week: MealWeek, id: String, date: String, slot: String,
    amount: String
  ) throws -> MealRequest {
    guard let old = week.Days.flatMap({ $0.Meals }).first(where: { $0.ID == id }),
      !old.Skipped, let lot = week.lot(for: old.ItemID),
      let left = week.Remaining[old.ItemID]
    else {
      throw API.Issue("訂正する食事を確認できません。")
    }
    guard date >= lot.Bought else {
      throw API.Issue("食べた日は購入日（" + lot.Bought + "）以降を選んでください。")
    }
    guard ["朝", "昼", "夜", "間食"].contains(slot),
      week.Days.first(where: { $0.Date == date })?.Meals.contains(where: {
        $0.Slot == slot && $0.Skipped
      }) != true
    else {
      throw API.Issue("食事の区分と「食べなかった」の記録を確認してください。")
    }
    guard let n = FoodDraft.amount(amount), n > 0, n <= left + old.Units else {
      throw API.Issue("今回の量は0より大きく、元の量と残量の合計以下で入力してください。")
    }
    guard date != old.Date || slot != old.Slot || n != old.Units else {
      throw API.Issue("変更がありません。")
    }
    let updated = Serving(
      ID: id, ItemID: old.ItemID, Date: date, Slot: slot, Units: n, Skipped: false)
    return MealRequest(
      Version: week.Version, Food: Change(Lot: nil, Meals: [updated]), Purchase: nil)
  }

  static func correctEnergy(_ week: MealWeek, itemID: String, text: String) throws -> MealRequest {
    guard let lot = week.lot(for: itemID),
      let index = lot.Items.firstIndex(where: { $0.ID == itemID })
    else {
      throw API.Issue("対象の食品を確認できません。")
    }
    var items = lot.Items
    let old = items[index]
    let kcal: Int?
    if text.isEmpty {
      kcal = nil
    } else {
      guard let value = Int(text), (0...100000).contains(value) else {
        throw API.Issue("概算kcalは0〜100000の整数で入力してください。")
      }
      kcal = value
    }
    guard old.Kcal != kcal else { throw API.Issue("変更がありません。") }
    items[index] = FoodItem(
      ID: old.ID, Name: old.Name, Unit: old.Unit, Units: old.Units, Kcal: kcal)
    let changed = FoodLot(
      ID: lot.ID, PhotoID: lot.PhotoID, PurchaseID: lot.PurchaseID,
      Bought: lot.Bought, Clock: lot.Clock, Items: items, Prices: lot.Prices)
    return MealRequest(Version: week.Version, Food: Change(Lot: changed, Meals: []), Purchase: nil)
  }

  static func link(_ lot: FoodLot, _ choice: Basket.Choice, version: String) -> MealRequest {
    let ref = Link(LotID: lot.ID, PreviousID: lot.PurchaseID, PurchaseID: choice.id, Unlink: false)
    return MealRequest(
      Version: version, Food: Change(Link: ref, Lot: nil, Meals: []), Purchase: nil)
  }
  static func unlink(_ lot: FoodLot, version: String) -> MealRequest {
    let ref = Link(LotID: lot.ID, PreviousID: lot.PurchaseID, PurchaseID: "", Unlink: true)
    return MealRequest(
      Version: version, Food: Change(Link: ref, Lot: nil, Meals: []), Purchase: nil)
  }
  struct Payment: Encodable {
    let Purchase: Basket.Purchase
    let PaymentDate: String
    let Distinct: Bool
    var SeparateBill = false
  }
  struct Answer: Encodable { let CSV, Scheduled, Choice: String }
  let Version: String
  let Food: Change
  let Purchase: Payment?
  var Decisions: [Answer] = []
}
struct MealReview: Decodable {
  struct Line: Decodable {
    let ID, Category, Date, Confidence: String
    let Yen: Int?
    var summary: String {
      let day = Date.isEmpty ? "日付未確認" : Date
      let state = Confidence == "confirmed" ? "確定" : Confidence == "estimated" ? "見込み" : "未確認"
      return day + " " + Category + " " + (Yen.map { String($0) + "円" } ?? "金額未確認") + "（" + state
        + "）"
    }
  }
  struct Pair: Decodable {
    let CSV, Scheduled: Line
    let CSVSource: String
    let CanLink: Bool
  }
  let Version, ID: String
  let Pairs, MatchedDebits: [Pair]?
  var ReceiptReference: String?

  func conflict(_ index: Int, choices: [Int: String]) -> Int? {
    guard let pairs = Pairs, pairs.indices.contains(index) else { return nil }
    let pair = pairs[index]
    return pairs.indices.first { i in
      i != index && choices[i] == "same"
        && (pairs[i].CSV.ID == pair.CSV.ID || pairs[i].Scheduled.ID == pair.Scheduled.ID)
    }
  }

  func answers(_ choices: [Int: String]) throws -> [MealRequest.Answer] {
    try (Pairs ?? []).enumerated().map { i, pair in
      guard let choice = choices[i], choice == "same" || choice == "distinct" else {
        throw API.Issue("照合候補" + String(i + 1) + "の計上方法を選んでください。")
      }
      if choice == "same" && (!pair.CanLink || conflict(i, choices: choices) != nil) {
        throw API.Issue("照合候補" + String(i + 1) + "は同じ支払いにできません。")
      }
      return MealRequest.Answer(CSV: pair.CSV.ID, Scheduled: pair.Scheduled.ID, Choice: choice)
    }
  }
}
struct Confirmation: Encodable { let ID, Version, OperationID: String }
struct Ack: Decodable {}
struct FoodDraft: Identifiable {
  let id = UUID().uuidString
  var name = ""
  var unit = "個" {
    didSet {
      if oldValue != unit { kcal = "" }
    }
  }
  var quantity = "1", eat = "1", kcal = "", price = ""

  // 初期の概算表は1個分。別の単位への換算は行わない。
  mutating func applyEstimate(_ estimates: [String: Int]) {
    kcal = unit == "個" ? estimates[name].map(String.init) ?? "" : ""
  }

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
  var method = "debit", transferID = "", billID = ""
  var separateBill = false
  var usesBill: Bool { method == "card" && !billID.isEmpty }
  func overlapsBill(_ basket: Basket) -> Bool {
    guard method == "card", !usesBill, let payment else { return false }
    let month = stamp(payment).prefix(7)
    return (basket.BillDates ?? []).contains { $0 >= stamp(bought) && $0.prefix(7) == month }
  }
  var usesTransfer: Bool { method == "charge" || method == "atm" }
  var distinct = false, mealOnly = false
  var useReference = false
  var csvKind = "bank", csvSource = "", transactionID = ""
  var payment: Date?
  var photoID = ""
  init(date: Date, photoID: String = "") {
    bought = date
    eaten = date
    self.photoID = photoID
  }
  mutating func fill(_ r: ReceiptReading, estimates: [String: Int]) {
    transferID = ""
    billID = ""
    separateBill = false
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
        var item = FoodDraft(name: line.name, eat: "0", price: String(line.price))
        item.applyEstimate(estimates)
        return item
      }
    }
  }
  func matches(_ basket: Basket, _ week: MealWeek) -> [Basket.Choice] {
    guard let amount = Int(total) else { return [] }
    return basket.choices(use: stamp(bought), amount: amount, week: week)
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
      if !total.isEmpty && !mealOnly {
        guard let value = Int(total), value > 0, value <= 999_999_999 else {
          throw API.Issue("支払合計は正の円整数で入力してください。")
        }
        let options = matches(basket, week)
        if !existing.isEmpty {
          guard options.contains(where: { $0.id == existing && !$0.used }) else {
            throw API.Issue("選んだ購入は関連付けできません。候補を選び直してください。")
          }
          purchaseID = existing
        } else {
          guard options.isEmpty || distinct else { throw API.Issue("同じ日の同額の購入を確認してください。") }
          let day = stamp(bought)
          let budgets = basket.foodBudgets(day)
          guard budgets.count == 1, let budget = budgets.first else {
            throw API.Issue(basket.hint(day) + "食事だけを記録することもできます。")
          }
          if usesTransfer {
            guard basket.transfers(method, on: day).contains(where: { $0.ID == transferID }),
              let a = basket.Capacity?[transferID] else {
              throw API.Issue("購入日以前の登録済みの出金を選んでください。")
            }
            guard value <= a.Remaining else {
              throw API.Issue("この出金に割り当てられるのは" + String(a.Remaining) + "円までです。")
            }
          }
          if usesBill {
            guard let bill = basket.bills(on: day).first(where: { $0.ID == billID }) else {
              throw API.Issue("購入日以降のカード請求を選び直してください。")
            }
            guard value <= bill.Remaining else {
              throw API.Issue("この請求に割り当てられるのは" + String(bill.Remaining) + "円までです。")
            }
          } else if method == "card" && (payment.map(stamp) ?? "") < stamp(bought) {
            throw API.Issue("カードの引落日を選んでください。")
          }
          if overlapsBill(basket) && !separateBill {
            throw API.Issue("同月の請求に含まれていないか確認してください。")
          }
          purchaseID = id
          let p = Basket.Purchase(
            ID: id, Use: stamp(bought), Label: "食費", BudgetID: budget.ID,
            Method: method, PaymentID: usesBill ? billID : usesTransfer ? transferID : "purchase/" + id, Amount: value)
          purchase = MealRequest.Payment(
            Purchase: p, PaymentDate: method == "card" && !usesBill ? payment.map(stamp) ?? "" : "",
            Distinct: distinct, SeparateBill: overlapsBill(basket) && separateBill)
        }
      }
      lot = FoodLot(
        ID: id, PhotoID: photoID, PurchaseID: purchaseID, Bought: stamp(bought), Clock: clock,
        Items: foods, Prices: prices)
    }
    var change = MealRequest.Change(Lot: lot, Meals: meals)
    if purchase != nil && !usesTransfer && !usesBill && useReference {
      let source = csvSource.trimmingCharacters(in: .whitespacesAndNewlines)
      let ref = transactionID.trimmingCharacters(in: .whitespacesAndNewlines)
      guard ["bank", "card_payment"].contains(csvKind), !source.isEmpty, !ref.isEmpty,
        (source + ref).rangeOfCharacter(from: .controlCharacters) == nil
      else {
        throw API.Issue("共通CSVの取得元と取引IDを両方入力してください。")
      }
      change.Reference = .init(Kind: csvKind, Source: source, ID: ref)
    }
    return MealRequest(Version: week.Version, Food: change, Purchase: purchase)
  }
}
