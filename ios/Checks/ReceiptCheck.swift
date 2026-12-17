import AppKit
import Foundation

@main
struct ReceiptCheck {
  static func fixture(_ rows: [String], size: CGFloat, ink: CGFloat = 0) -> Data {
    let width = 900
    let height = rows.count * 90 + 100
    let image = NSBitmapImageRep(
      bitmapDataPlanes: nil, pixelsWide: width, pixelsHigh: height, bitsPerSample: 8,
      samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
      bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: image)
    NSColor.white.setFill()
    NSRect(x: 0, y: 0, width: width, height: height).fill()
    for (i, line) in rows.enumerated() {
      let attr: [NSAttributedString.Key: Any] = [
        .font: NSFont.systemFont(ofSize: size), .foregroundColor: NSColor(white: ink, alpha: 1),
      ]
      let segments = line.components(separatedBy: "|")
      for (j, part) in segments.enumerated() {
        (part as NSString).draw(
          at: NSPoint(x: j == 0 ? 35 : 615, y: height - 100 - i * 90), withAttributes: attr)
      }
    }
    NSGraphicsContext.restoreGraphicsState()
    return image.representation(using: .png, properties: [:])!
  }
  static func checkReceiptChoices() throws {
    func line(_ id: String) -> MealReview.Line {
      .init(ID: id, Category: "食費", Date: "2032-02-15", Confidence: "confirmed", Yen: -12)
    }
    func pair(_ a: String, _ b: String, _ enabled: Bool = true) -> MealReview.Pair {
      .init(CSV: line(a), Scheduled: line(b), CSVSource: "bank/demo", CanLink: enabled)
    }
    let review = MealReview(Version: "v", ID: "", Pairs: [
      pair("a", "x"), pair("a", "y"), pair("b", "x"), pair("b", "y"), pair("c", "z", false),
    ], MatchedDebits: nil)
    let valid = [0: "same", 1: "distinct", 2: "distinct", 3: "same", 4: "distinct"]
    let answers = try review.answers(valid)
    precondition(answers.count == 5 && answers[3].CSV == "b")
    for i in [1, 2, 4] {
      var invalid = valid
      invalid[i] = "same"
      precondition((try? review.answers(invalid)) == nil)
    }
    precondition((try? review.answers([:])) == nil)
    precondition(review.conflict(0, choices: [1: "same"]) == 1)
    precondition(review.conflict(2, choices: [0: "same"]) == 0)
    precondition(review.conflict(3, choices: valid) == nil)
  }

  static func main() async throws {
    try checkReceiptChoices()
    let missing = ReceiptReading.parse(["合計 ¥12,34", "おにぎり ¥159", "内税 ¥11", "お釣り ¥500"])
    precondition(missing.total == nil && missing.items.isEmpty)
    let r = ReceiptReading.parse([
      "2032年4月3日 12:31", "おにぎり　￥１８０", "食パン 220円", "小計 400", "消費税 32", "合 計 ￥４３２", "お預り 500",
      "お釣り 68",
    ])
    precondition(
      r.date == "2032-04-03" && r.clock == "12:31" && r.total == 432
        && r.items.map(\.name) == ["おにぎり", "食パン"])
    precondition(ReceiptReading.parse(["合計 490", "合計 500"]).total == nil)
    precondition(ReceiptReading.parse(["2032/02/30"]).date == nil)
    for row in ["2033/05/0416:08", "２０３３－０５－０４１６：０８"] {
      let joined = ReceiptReading.parse([row])
      precondition(joined.date == "2033-05-04" && joined.clock == "16:08")
    }
    for row in ["2033/02/2916:08", "2033/05/0424:08", "2033/05/0416:60", "12345616:08",
                "2033/5/416:08", "2033/05/0416:081"] {
      precondition(ReceiptReading.parse([row]).clock == nil)
    }
    precondition(ReceiptReading.parse(["2033/05/0416:08", "17:08"]).clock == nil)
    let cases: [([String], Int, [String], [Int], CGFloat)] = [
      (
        ["サンプル商店", "2032/04/03 12:31", "おにぎり|¥180", "食パン|¥220", "合計|¥400"], 400, ["おにぎり", "食パン"],
        [180, 220], 44
      ),
      (
        ["テストストア", "2032/04/03 12:31", "バナナ|¥198", "牛乳|¥235", "小計|¥433", "合計|¥433", "お釣り|¥67"], 433,
        ["バナナ", "牛乳"], [198, 235], 36
      ),
      (
        ["架空スーパー", "2032/04/03 12:31", "サンドイッチ|¥320", "ゆで卵|¥110", "合計|¥430"], 430,
        ["サンドイッチ", "ゆで卵"], [320, 110], 30
      ),
    ]
    for (lines, total, names, prices, font) in cases {
      let result = try ReceiptReading.recognize(fixture(lines, size: font))
      precondition(
        result.total == total && result.items.map(\.name) == names
          && result.items.map(\.price) == prices && result.date == "2032-04-03"
          && result.clock == "12:31")
      print(
        "font", font, "total", result.total == total, "items", result.items.map(\.name) == names,
        "amounts", result.items.map(\.price) == prices, "date", result.date == "2032-04-03", "time",
        result.clock == "12:31", "seen", result.items.map(\.name), result.total as Any)
    }

    try checkFoodUnits()
    checkAdjustments()
    if CommandLine.arguments.contains("--stress") { try checkDifficultPrint() }
    try checkChoices()
    if CommandLine.arguments.contains("--demo") {
      try await verify(fixture(cases[0].0, size: cases[0].4))
    }
  }

  static func checkFoodUnits() throws {
    let estimates = ["バナナ": 90, "おにぎり": 180]
    var food = FoodDraft(unit: "g", quantity: "100", eat: "50")
    food.name = "バナナ"
    food.applyEstimate(estimates)
    precondition(food.item != nil && food.item?.Kcal == nil)
    food.kcal = "1"
    food.eat = "30"
    precondition(food.item?.Kcal == 1)
    food.unit = "ml"
    precondition(food.item?.Kcal == nil)
    food.unit = "個"
    food.name = "おにぎり"
    food.applyEstimate(estimates)
    precondition(food.item?.Kcal == 180)
    food.name = "未登録"
    food.applyEstimate(estimates)
    precondition(food.item?.Kcal == nil)

    let image = fixture(["テストストア", "2032/04/03 12:31", "バナナ|¥100", "合計|¥100"], size: 36)
    let receipt = try ReceiptReading.recognize(image)
    var draft = MealDraft(date: Date(), photoID: "sample")
    draft.fill(receipt, estimates: estimates)
    precondition(draft.items[0].item?.Kcal == 90 && draft.items[0].eat == "0")
    draft.items[0].unit = "g"
    precondition(draft.items[0].item?.Kcal == nil)
    draft.items[0].name = "おにぎり"
    draft.items[0].applyEstimate(estimates)
    precondition(draft.items[0].item?.Kcal == nil && draft.total == "100")
  }

  static func checkAdjustments() {
    let discount = ReceiptReading.parse([
      "バナナ ￥２５０", "会計値引 -¥10", "クーポン利用 20円", "まとめ買い割引 15円", "パン ¥180",
      "軽減対象 385", "８％対象額 ￥３８５", "うち消費税 ¥28", "合計 ￥３８５",
    ])
    precondition(discount.hasDiscount && discount.amountMismatch && discount.uncertain == 0)
    precondition(discount.items.map(\.name) == ["バナナ", "パン"] && discount.total == 385)
    var draft = MealDraft(date: Date())
    draft.fill(discount, estimates: [:])
    precondition(draft.total == "385" && draft.items.map(\.price) == ["250", "180"])
    precondition(discount.reviewNotes.contains { $0.contains("支払合計が異なります") })
    let faint = ReceiptReading.parse(["", "パン ¥18?", "合計 ¥1,8", "お支払額 ¥180"])
    precondition(faint.items.isEmpty && faint.total == nil && faint.uncertain > 0)
    precondition(faint.reviewNotes.contains { $0.contains("支払合計は未確認") })
    precondition(faint.reviewNotes.contains { $0.contains("購入時刻は未確認") })
    precondition(faint.reviewMessage.contains("食品を判別できません"))
    precondition(faint.reviewMessage.contains("手入力"))
    precondition(!faint.reviewMessage.contains("実行できません"))
    precondition(ReceiptReading.recognitionFailure.contains("実行できません"))
    precondition(ReceiptReading.recognitionFailure.contains("外部AIに送信しません"))
    var manual = MealDraft(date: Date())
    manual.fill(faint, estimates: [:])
    precondition(manual.total.isEmpty)
    manual.total = "180"
    precondition(manual.total == "180")
    let ordinary = ReceiptReading.parse(["クーポン付きパン ¥200", "合計 ¥200"])
    precondition(!ordinary.hasDiscount && !ordinary.amountMismatch && ordinary.items.count == 1)
  }

  static func checkDifficultPrint() throws {
    let tests: [(String, [String], CGFloat, Int)] = [
      ("discount", ["おにぎり|¥180", "食パン|¥220", "会計値引|¥30", "クーポン|¥20", "合計|¥350"], 0, 350),
      (
        "tax", ["おにぎり|¥180", "食パン|¥220", "8%対象|¥180", "10%対象|¥220", "うち消費税|¥33", "合計|¥400"], 0, 400
      ),
      ("faint", ["おにぎり|¥180", "食パン|¥220", "合計|¥400"], 0.85, 400),
      (
        "combined", ["おにぎり|¥180", "食パン|¥220", "まとめ買い割引|¥20", "軽減対象|¥380", "税込合計|¥380", "お釣り|¥120"],
        0.55, 380
      ),
    ]
    var passed = 0
    for (label, lines, ink, total) in tests {
      let data = fixture(["サンプル商店", "2032/04/03 12:31"] + lines, size: 36, ink: ink)
      let start = ContinuousClock.now
      let r = try ReceiptReading.recognize(data)
      let elapsed = start.duration(to: .now)
      let exact = r.items.map(\.name) == ["おにぎり", "食パン"] && r.items.map(\.price) == [180, 220]
      if exact && r.total == total && r.date == "2032-04-03" && r.clock == "12:31"
        && r.hasDiscount == (total != 400) && r.amountMismatch == (total != 400)
      {
        passed += 1
      }
      print(
        label, elapsed, "items", exact, "total", r.total == total, "date", r.date == "2032-04-03",
        "time", r.clock == "12:31", "seen", r.items.map(\.name), "uncertain", r.uncertain)
    }
    print("matched", passed, "of", tests.count)
    if passed != tests.count { exit(1) }
  }

  static func checkChoices() throws {
    let bought = "2034-12-30"
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX")
    f.dateFormat = "yyyy-MM-dd"
    let purchases = ["a", "b"].map { id in
      Basket.Purchase(
        ID: id, Use: bought, Label: "昼食", BudgetID: "food", Method: "card",
        PaymentID: "purchase/" + id, Amount: 120)
    }
    let ledger = Basket(
      Version: "v", Periods: [.init(Start: "2034-12-15", End: "2035-01-14")],
      ForecastStart: "2034-12-15",
      Budgets: [
        .init(
          ID: "food", Category: "食費", Start: "2034-12-15", End: "2035-01-14", Limit: 800, Spent: 240
        )
      ],
      MealBudgets: [.init(ID: "food", Start: "2034-12-15", End: "2035-01-14", Remaining: 560)],
      Purchases: purchases, Linked: ["purchase/b": "csv/b"],
      Automatic: [
        "purchase/a": .init(
          ID: "purchase/a", Category: "昼食", Date: "2035-01-10", Confidence: "estimated"),
        "purchase/b": .init(
          ID: "purchase/b", Category: "元の予定", Date: "2035-01-11", Confidence: "estimated"),
      ],
      Payments: [.init(ID: "csv/b", Category: "引落明細", Date: "2035-01-11", Confidence: "confirmed")])
    precondition(ledger.foodBudgets("2034-12-14").isEmpty)
    precondition(ledger.foodBudgets("2034-12-15").first?.Remaining == 560)
    precondition(ledger.foodBudgets("2035-01-14").first?.ID == "food")
    precondition(ledger.foodBudgets("2035-01-15").isEmpty)
    func week(_ ids: [String]) -> MealWeek {
      let lots = ids.map {
        FoodLot(
          ID: $0, PhotoID: "", PurchaseID: $0, Bought: bought, Clock: "", Items: [], Prices: nil)
      }
      return MealWeek(
        Version: "v", Start: bought, End: "2035-01-05", Known: false, Partial: true, Kcal: 0,
        Days: [], Lots: lots, Remaining: [:], Estimates: [:])
    }
    var draft = MealDraft(date: f.date(from: bought)!)
    draft.items[0].name = "昼食"
    draft.total = "120"
    let options = draft.matches(ledger, week(["a"]))
    precondition(options.count == 2 && options[0].used && !options[1].used)
    precondition(options[0].label.contains("2035-01-10 昼食（見込み）"))
    precondition(options[1].label.contains("2035-01-11 引落明細（確定）"))
    draft.existing = "b"
    let request = try draft.build(week(["a"]), ledger)
    precondition(request.Purchase == nil && request.Food.Lot?.PurchaseID == "b")
    for id in ["", "b", "missing"] {
      draft.existing = id
      do {
        _ = try draft.build(week(["a", "b"]), ledger)
        preconditionFailure("missing confirmation")
      } catch is API.Issue {}
    }
    draft.existing = ""
    draft.distinct = true
    let distinct = try draft.build(week(["a", "b"]), ledger)
    precondition(distinct.Purchase?.Distinct == true)

    var withBills = ledger
    withBills.BillOptions = [
      .init(ID: "bill/A/2035-01", Card: "A", Payment: "2035-01-10", Remaining: 110, Confirmed: true)
    ]
    withBills.BillDates = ["2035-01-10"]
    var card = draft
    card.total = "111"
    card.method = "card"
    card.billID = "bill/A/2035-01"
    card.payment = f.date(from: "2035-01-12")
    card.useReference = true
    card.separateBill = true
    do {
      _ = try card.build(week([]), withBills)
      preconditionFailure("上限超過")
    } catch is API.Issue {}
    card.total = "110"
    let assigned = try card.build(week([]), withBills)
    precondition(assigned.Purchase?.Purchase.PaymentID == card.billID)
    precondition(assigned.Purchase?.PaymentDate == "" && assigned.Food.Reference == nil)
    precondition(assigned.Purchase?.SeparateBill == false)
    card.billID = ""
    card.useReference = false
    card.separateBill = false
    do {
      _ = try card.build(week([]), withBills)
      preconditionFailure("同月の別払いには確認が必要")
    } catch is API.Issue {}
    card.separateBill = true
    let standalone = try card.build(week([]), withBills)
    precondition(standalone.Purchase?.SeparateBill == true)
    precondition(standalone.Purchase?.PaymentDate == "2035-01-12")
  }

  static func verify(_ image: Data) async throws {
    let date = "2032-04-03"
    let day = try await API.read(date)
    precondition(day.Photos.isEmpty && day.Grams == 0)
    try await API.save(
      Change(Date: date, OriginalDate: "", Revision: day.Revision, Grams: 0, Photo: image))
    let photo = try await API.read(date).Photos[0].ID
    let path = "meals?date=" + date
    let before: MealWeek = try await API.request(path)
    let initial: Basket = try await API.request("purchases")
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX")
    f.dateFormat = "yyyy-MM-dd"
    var draft = MealDraft(date: f.date(from: date)!, photoID: photo)
    draft.fill(try ReceiptReading.recognize(image), estimates: before.Estimates)
    precondition(draft.items.allSatisfy { $0.eat == "0" })
    draft.items[0].eat = "0.5"
    draft.items[0].kcal = "202"
    draft.method = "card"
    draft.payment = f.date(from: "2032-05-10")
    precondition(initial.ForecastStart == "2032-03-15")
    precondition(initial.outsideForecast("2032-09-15") && !initial.outsideForecast("2032-09-14"))
    var earlier = draft
    earlier.bought = f.date(from: "2032-03-14")!
    do {
      _ = try earlier.build(before, initial)
      preconditionFailure("outside purchase")
    } catch let error as API.Issue {
      precondition(error.localizedDescription.contains("2032-03-15"))
    }
    earlier.mealOnly = true
    let only = try earlier.build(before, initial)
    precondition(only.Purchase == nil && only.Food.Lot?.PurchaseID == "")
    precondition(only.Food.Lot?.Bought == "2032-03-14" && only.Food.Meals.first?.Date == date)
    precondition(only.Food.Lot?.Prices?[draft.items[0].id] == 180 && earlier.total == "400")
    let id = draft.items[0].id
    func commit(_ payload: MealRequest) async throws {
      let result: MealReview = try await API.request(
        "facts/review", body: JSONEncoder().encode(payload))
      precondition(!result.ID.isEmpty)
      let token = Confirmation(
        ID: result.ID, Version: result.Version, OperationID: UUID().uuidString)
      for _ in 0..<2 {
        let _: Ack = try await API.request("facts/confirm", body: JSONEncoder().encode(token))
      }
    }
    try await commit(draft.build(before, initial))
    let half: MealWeek = try await API.request(path)
    precondition(
      half.Remaining[id] == 500 && half.lot(for: id)?.Prices?[id] == 180
        && half.lot(for: id)?.PhotoID == photo)
    var next = MealDraft(date: f.date(from: "2032-04-04")!)
    next.source = .stock
    next.stockID = id
    next.portion = "0.5"
    let midway: Basket = try await API.request("purchases")
    try await commit(next.build(half, midway))
    let done: MealWeek = try await API.request(path)
    let final: Basket = try await API.request("purchases")
    precondition(done.Remaining[id] == 0 && done.Kcal == before.Kcal + 202)
    precondition(
      final.Purchases?.count == (initial.Purchases?.count ?? 0) + 1
        && final.Purchases?.first { $0.ID == draft.id }?.Amount == 400)
    var separate = MealDraft(date: f.date(from: date)!)
    separate.items = [FoodDraft(name: "追加の食品", kcal: "100")]
    separate.total = "180"
    separate.mealOnly = true
    separate.eaten = next.eaten
    let item = separate.items[0].id
    try await commit(separate.build(done, final))
    let mealOnly: MealWeek = try await API.request(path)
    let basket: Basket = try await API.request("purchases")
    precondition(mealOnly.Remaining[item] == 0 && basket.Purchases?.count == final.Purchases?.count)
    separate.mealOnly = false
    let payment = try separate.build(mealOnly, basket).Purchase!
    try await commit(
      MealRequest(Version: mealOnly.Version, Food: .init(Lot: nil, Meals: []), Purchase: payment))
    let waiting: MealWeek = try await API.request(path)
    let updated: Basket = try await API.request("purchases")
    let choice = updated.choices(use: date, amount: nil, week: waiting).first {
      $0.id == separate.id && !$0.used
    }!
    try await commit(.link(waiting.lot(for: item)!, choice, version: waiting.Version))
    let attached: MealWeek = try await API.request(path)
    let result: Basket = try await API.request("purchases")
    precondition(
      attached.lot(for: item)?.PurchaseID == separate.id && attached.Remaining[item] == 0)
    precondition(
      attached.Kcal == waiting.Kcal && result.Purchases?.count == updated.Purchases?.count)
    precondition(result.Budgets.map(\.Spent) == updated.Budgets.map(\.Spent))
    try await commit(.unlink(attached.lot(for: item)!, version: attached.Version))
    let released: MealWeek = try await API.request(path)
    precondition(released.lot(for: item)?.PurchaseID == "")
    let replacement = result.choices(use: date, amount: nil, week: released).first {
      $0.id == separate.id && !$0.used
    }!
    try await commit(.link(released.lot(for: id)!, replacement, version: released.Version))
    let corrected: MealWeek = try await API.request(path)
    let unchanged: Basket = try await API.request("purchases")
    precondition(corrected.lot(for: id)?.PurchaseID == separate.id)
    precondition(
      corrected.lot(for: id)?.PhotoID == photo && corrected.lot(for: id)?.Prices?[id] == 180)
    precondition(attached.Remaining == corrected.Remaining && attached.Kcal == corrected.Kcal)
    precondition(unchanged.Purchases?.map(\.ID) == result.Purchases?.map(\.ID))
    precondition(unchanged.Budgets.map(\.Spent) == result.Budgets.map(\.Spent))
    // 1個を半分ずつ2日に分けた記録で、未確認、0、補完を区別する。
    for bad in ["202", "-1", "2.5", "100001"] {
      do {
        _ = try MealRequest.correctEnergy(corrected, itemID: id, text: bad)
        preconditionFailure("energy")
      } catch is API.Issue {}
    }
    var current = corrected
    for value in ["", "0", "300"] {
      let update = try MealRequest.correctEnergy(current, itemID: id, text: value)
      precondition(update.Food.Meals.isEmpty && update.Purchase == nil && update.Food.Link == nil)
      try await commit(update)
      current = try await API.request(path)
      let lot = current.lot(for: id)!
      precondition(lot.Items.first(where: { $0.ID == id })?.Kcal == Int(value))
      precondition(lot.PhotoID == photo && lot.PurchaseID == separate.id && lot.Prices?[id] == 180)
      precondition(current.Remaining == corrected.Remaining)
      let perDay = (Int(value) ?? 0) / 2
      for day in ["2032-04-03", "2032-04-04"] {
        let now = current.Days.first(where: { $0.Date == day })!
        let old = corrected.Days.first(where: { $0.Date == day })!
        precondition(now.Kcal == old.Kcal - 101 + perDay)
        precondition(now.Meals.map(\.ID) == old.Meals.map(\.ID))
        if day == "2032-04-03" { precondition(now.Known == !value.isEmpty) }
      }
      precondition(current.Kcal == corrected.Kcal - 202 + perDay * 2)
      let purchases: Basket = try await API.request("purchases")
      precondition(purchases.Purchases?.map(\.ID) == unchanged.Purchases?.map(\.ID))
      precondition(purchases.Purchases?.map(\.Amount) == unchanged.Purchases?.map(\.Amount))
      precondition(purchases.Budgets.map(\.Spent) == unchanged.Budgets.map(\.Spent))
    }
    let original = current.Days.first(where: { $0.Date == "2032-04-04" })!.Meals.first(where: {
      $0.ItemID == id
    })!
    let nextPath = "meals?date=2032-04-05"
    let upcoming: MealWeek = try await API.request(nextPath)
    precondition(upcoming.Start == "2032-04-05")
    for (day, amount) in [
      ("2032-04-02", "0.5"), ("2032-04-05", "0.501"), ("2032-04-05", "0"), ("2032-04-05", "0.0001"),
    ] {
      do {
        _ = try MealRequest.correctServing(
          current, id: original.ID, date: day, slot: "間食", amount: amount)
        preconditionFailure("serving")
      } catch is API.Issue {}
    }
    let move = try MealRequest.correctServing(
      current, id: original.ID, date: "2032-04-05", slot: "間食", amount: "0.25")
    precondition(move.Purchase == nil && move.Food.Lot == nil && move.Food.Meals.count == 1)
    try await commit(move)
    let source: MealWeek = try await API.request(path)
    let destination: MealWeek = try await API.request(nextPath)
    precondition(source.Kcal == current.Kcal - 150 && destination.Kcal == upcoming.Kcal + 75)
    precondition(!source.Days.flatMap { $0.Meals }.contains { $0.ID == original.ID })
    let moved = destination.Days[0].Meals.filter { $0.ID == original.ID }
    precondition(
      moved.count == 1 && moved[0].Slot == "間食" && moved[0].ItemID == id && moved[0].Units == 250)
    precondition(destination.Remaining[id] == 250 && source.Remaining[id] == 250)
    precondition(
      destination.lot(for: id)?.PhotoID == photo
        && destination.lot(for: id)?.PurchaseID == separate.id)
    let remove = MealRequest.removeServing(moved[0], version: destination.Version)
    precondition(
      remove.Food.Remove == [original.ID] && remove.Food.Lot == nil && remove.Food.Meals.isEmpty
        && remove.Purchase == nil)
    try await commit(remove)
    let restored: MealWeek = try await API.request(nextPath)
    precondition(restored.Remaining[id] == 500 && restored.Days[0].Meals.isEmpty)
    precondition(!restored.Days[0].Known && restored.Kcal == upcoming.Kcal)
    let prior: MealWeek = try await API.request(path)
    precondition(
      prior.Kcal == source.Kcal
        && prior.Days.flatMap { $0.Meals }.map(\.ID) == source.Days.flatMap { $0.Meals }.map(\.ID))
    var skip = MealDraft(date: f.date(from: "2032-04-05")!)
    skip.source = .skip
    skip.slot = "昼"
    let stock: Basket = try await API.request("purchases")
    try await commit(skip.build(restored, stock))
    let skipped: MealWeek = try await API.request(nextPath)
    let lunch = skipped.Days[0]
    precondition(lunch.Known && lunch.Kcal == 0 && lunch.Meals.count == 1 && lunch.Meals[0].Skipped)
    precondition(lunch.Missing?.contains("昼") != true)
    try await commit(.removeServing(lunch.Meals[0], version: skipped.Version))
    let cleared: MealWeek = try await API.request(nextPath)
    precondition(
      !cleared.Days[0].Known && cleared.Days[0].Missing?.contains("昼") == true
        && cleared.Remaining == restored.Remaining)
    let available: Basket = try await API.request("purchases")
    skip.source = .stock
    skip.stockID = id
    skip.portion = "0.5"
    try await commit(skip.build(cleared, available))
    let reentered: MealWeek = try await API.request(nextPath)
    precondition(reentered.Days[0].Meals.count == 1 && reentered.Days[0].Meals[0].Slot == "昼")
    precondition(reentered.Remaining[id] == 0 && reentered.Days[0].Kcal == 150)
    precondition(
      reentered.lot(for: id)?.PhotoID == photo && reentered.lot(for: id)?.PurchaseID == separate.id)
    let kept: Basket = try await API.request("purchases")
    precondition(kept.Purchases?.map(\.ID) == unchanged.Purchases?.map(\.ID))
    precondition(kept.Purchases?.map(\.Amount) == unchanged.Purchases?.map(\.Amount))
    precondition(kept.Budgets.map(\.Spent) == unchanged.Budgets.map(\.Spent))
    let (stored, response) = try await URLSession.shared.data(
      from: URL(string: API.endpoint + "?photo=" + photo)!)
    precondition((response as? HTTPURLResponse)?.statusCode == 200 && stored == image)
    print("demo OK")
  }
}
