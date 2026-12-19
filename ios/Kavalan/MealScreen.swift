import SwiftUI

struct MealRoute: Identifiable {
  let id = UUID()
  let date: Date
  let photo: String
}

struct MealScreen: View {
  @Environment(\.dismiss) private var dismiss
  private enum Field: Hashable {
    case portion, clock, total, correction, csvSource, transactionID
    case name(FoodDraft.ID)
    case price(FoodDraft.ID)
    case unit(FoodDraft.ID)
    case quantity(FoodDraft.ID)
    case eat(FoodDraft.ID)
    case kcal(FoodDraft.ID)
  }
  @FocusState private var activeField: Field?
  let route: MealRoute
  @State private var draft: MealDraft
  @State private var week: MealWeek?
  @State private var basket: Basket?
  @State private var image: UIImage?
  @State private var note = ""
  @State private var warning = ""
  @State private var busy = false
  @State private var request: MealRequest?
  @State private var review: MealReview?
  @State private var decisions = [Int: String]()
  @State private var pending: Confirmation?
  @State private var viewing: URL?
  @State private var saved = false
  @State private var serving: Serving?
  @State private var revisedDate = Date()
  @State private var revisedSlot = ""
  @State private var revisedAmount = ""
  @State private var correcting: FoodItem?
  @State private var revisedEnergy = ""
  @State private var correctionNotice = ""
  @State private var linked: FoodLot?

  init(route: MealRoute) {
    self.route = route
    _draft = State(initialValue: MealDraft(date: route.date, photoID: route.photo))
  }
  private var submitTitle: String {
    if pending != nil { return "保存結果を確認" }
    if request?.Food.Remove != nil { return "この記録を取り消す" }
    return review?.ID.isEmpty == false ? "記録を保存" : "反映結果を確認"
  }
  var body: some View {
    NavigationStack {
      Form {
        if let review, let request {
          confirmation(request, review)
        } else if let serving, let week {
          servingEditor(serving, week)
        } else if let correcting {
          Section(correcting.Name + " ・ 1" + correcting.Unit + "あたり") {
            TextField("概算kcal", text: $revisedEnergy).keyboardType(.numberPad)
              .focused($activeField, equals: .correction).accessibilityIdentifier("revisedEnergy")
            Text("空欄は未確認です。同じ購入分を別の日に食べた記録も再計算します。支出や写真は変わりません。").font(.footnote)
            Button("訂正をやめる") {
              self.correcting = nil
              warning = ""
            }
          }
        } else if let week, let basket {
          if !correctionNotice.isEmpty { Text(correctionNotice) }
          if route.photo.isEmpty {
            summary(week)
          } else {
            Section("保存したレシート") {
              if let image {
                Image(uiImage: image).resizable().scaledToFit().frame(maxHeight: 240)
                  .accessibilityLabel("レシートの原本")
              } else if !busy {
                Button("原本を再読み込み") { Task { await retryOriginal() } }
              }
              Text(note).font(.footnote)
            }
          }
          if !saved || linked != nil { purchaseLinks(week, basket) }
          if saved && route.photo.isEmpty && !note.isEmpty { Text(note).font(.footnote) }
          if let linked {
            Section(linked.Bought + " " + linked.Clock) {
              ForEach(linked.Items, id: \.ID) { item in
                Text(
                  item.Name + "　" + (linked.Prices?[item.ID].map { String($0) + "円" } ?? "金額未確認"))
              }
            }
          } else if !saved {
            entry(week, basket)
          }
        } else if !busy && !saved {
          Button("読み込み直す") { Task { await load() } }
        }
      }.disabled(busy).scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom) {
          VStack(spacing: 6) {
            if busy { ProgressView() }
            if !warning.isEmpty { Text(warning).font(.footnote).foregroundStyle(.red) }
            if !busy && (!saved || review != nil) && week != nil {
              Button(action: { Task { await submit() } }) {
                Text(submitTitle)
                  .frame(maxWidth: .infinity)
              }.buttonStyle(.borderedProminent)
            }
          }.padding().background(.regularMaterial)
        }
        .navigationTitle(
          review != nil ? "反映前の確認" : linked != nil ? "登録済み" : saved ? "保存しました" : "食事と購入"
        )
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .confirmationAction) {
            if activeField != nil { Button("入力完了") { activeField = nil } }
          }
          ToolbarItem(placement: .cancellationAction) {
            Button(saved && review == nil ? "完了" : "閉じる") { Task { await discard(close: true) } }
              .disabled(
                busy || pending != nil)
          }
        }
        .interactiveDismissDisabled(busy || review != nil)
        .task { await load() }
        .sheet(isPresented: Binding(get: { viewing != nil }, set: { if !$0 { viewing = nil } })) {
          NavigationStack {
            ReceiptPreview(url: viewing).toolbar { Button("閉じる") { viewing = nil } }
          }
        }
    }
  }
  @ViewBuilder private func servingEditor(_ original: Serving, _ week: MealWeek) -> some View {
    if let lot = week.lot(for: original.ItemID),
      let item = lot.Items.first(where: { $0.ID == original.ItemID })
    {
      Section(item.Name + " ・ 購入日 " + lot.Bought) {
        DatePicker("食べた日", selection: $revisedDate, displayedComponents: .date)
        Picker("区分", selection: $revisedSlot) {
          ForEach(["朝", "昼", "夜", "間食"], id: \.self) { Text($0) }
        }.pickerStyle(.segmented)
        LabeledContent("食べた量（" + item.Unit + "）") {
          TextField("食べた量", text: $revisedAmount).keyboardType(.decimalPad)
            .multilineTextAlignment(.trailing).focused($activeField, equals: .correction)
            .accessibilityIdentifier("revisedAmount")
        }
        let limit = original.Units + (week.Remaining[item.ID] ?? 0)
        Text("元の量を含めて" + String(Double(limit) / 1000) + item.Unit + "まで入力できます。").font(.footnote)
        Button("訂正をやめる") {
          serving = nil
          warning = ""
        }
      }
    }
  }

  private func removalButton(_ meal: Serving, _ week: MealWeek) -> some View {
    Button("取り消しを確認") {
      Task { await submit(.removeServing(meal, version: week.Version)) }
    }.buttonStyle(.borderless)
  }

  @ViewBuilder func summary(_ week: MealWeek) -> some View {
    if let day = week.Days.first(where: { $0.Date == stamp(saved ? draft.eaten : route.date) }) {
      Section(day.Date) {
        Text(day.label).font(.headline)
        if let missing = day.Missing {
          Text("未記録　" + missing.joined(separator: "・")).font(.caption)
        }
        Text(week.Start + "〜" + week.End).font(.caption)
        Text(
          week.Known
            ? "週合計　" + String(week.Kcal) + " kcal" + (week.Partial ? "（記録した分のみ）" : "") : "週の摂取量は未確認"
        ).font(.footnote)
        ForEach(day.Meals, id: \.ID) { meal in
          if meal.Skipped {
            VStack(alignment: .leading) {
              Text(meal.Slot + " ・ 食べなかった")
              if !saved { removalButton(meal, week) }
            }
          } else if let lot = week.lot(for: meal.ItemID),
            let item = lot.Items.first(where: { $0.ID == meal.ItemID })
          {
            VStack(alignment: .leading) {
              Text(meal.Slot + " ・ " + item.Name)
              Text(
                String(Double(meal.Units) / 1000) + item.Unit + "　"
                  + (item.Kcal.map { String(($0 * meal.Units + 500) / 1000) + " kcal（概算）" } ?? "未確認")
              ).font(.footnote)
              if !saved {
                Button("日付・区分・量を訂正") {
                  warning = ""
                  correctionNotice = ""
                  revisedDate = route.date
                  revisedSlot = meal.Slot
                  revisedAmount = String(Double(meal.Units) / 1000)
                  serving = meal
                }.buttonStyle(.borderless)
                Button(item.Kcal == nil ? "概算kcalを入力" : "概算kcalを訂正") {
                  warning = ""
                  correctionNotice = ""
                  revisedEnergy = item.Kcal.map(String.init) ?? ""
                  correcting = item
                }.buttonStyle(.borderless)
                removalButton(meal, week)
              }
              if let price = lot.Prices?[item.ID] {
                Text("品目金額　" + String(price) + "円").font(.caption)
              }
              if !lot.PhotoID.isEmpty {
                Button("元のレシートを開く") {
                  viewing = URL(string: API.endpoint + "?photo=" + lot.PhotoID)
                }.buttonStyle(.borderless)
              }
            }
          }
        }
      }
    }
  }
  @ViewBuilder func purchaseLinks(_ week: MealWeek, _ basket: Basket) -> some View {
    let day = stamp(route.date)
    let eaten = Set(week.Days.first { $0.Date == day }?.Meals.map(\.ItemID) ?? [])
    let lots = (week.Lots ?? []).filter { lot in
      route.photo.isEmpty
        ? lot.Bought == day || lot.Items.contains { eaten.contains($0.ID) }
        : lot.PhotoID == route.photo
    }
    if !lots.isEmpty {
      Section("保存した食品と購入") {
        ForEach(lots, id: \.ID) { lot in
          DisclosureGroup(lot.Bought + "　" + lot.Items.map(\.Name).joined(separator: "・")) {
            let choices = basket.choices(use: lot.Bought, amount: nil, week: week)
            if !lot.PhotoID.isEmpty {
              Button("レシートを確認") { viewing = URL(string: API.endpoint + "?photo=" + lot.PhotoID) }
            }
            if !lot.PurchaseID.isEmpty {
              Text("関連付け済み")
              Text(choices.first { $0.id == lot.PurchaseID }?.label ?? "購入情報を確認できません。")
              Button("関連付けを解除する") {
                Task { await submit(.unlink(lot, version: week.Version)) }
              }.buttonStyle(.borderless)
            }
            let alternatives = choices.filter { $0.id != lot.PurchaseID }
            if choices.isEmpty { Text("この日の購入は未登録です。") }
            if !alternatives.isEmpty {
              Text(
                lot.PurchaseID.isEmpty
                  ? "購入日が同じ候補です。金額と支払元を確認して選んでください。" : "別の購入に訂正する場合は、変更先を選んでください。"
              ).font(.footnote)
              ForEach(alternatives) { choice in
                if choice.used {
                  Text(choice.label + "\n食事に関連付け済み").foregroundStyle(.secondary)
                } else {
                  Button(choice.label) {
                    Task { await submit(.link(lot, choice, version: week.Version)) }
                  }.buttonStyle(.borderless)
                }
              }
            }
          }
        }
      }
    }
  }
  @ViewBuilder func entry(_ week: MealWeek, _ basket: Basket) -> some View {
    Section("食べた日と区分") {
      if route.photo.isEmpty {
        Picker("入力方法", selection: $draft.source) {
          ForEach(MealSource.allCases, id: \.self) { Text($0.rawValue).tag($0) }
        }
      }
      DatePicker("食べた日", selection: $draft.eaten, displayedComponents: .date)
      Picker("区分", selection: $draft.slot) {
        ForEach(["朝", "昼", "夜", "間食"], id: \.self) { Text($0) }
      }.pickerStyle(.segmented)
    }
    switch draft.source {
    case .skip: Text("食べなかった記録は0 kcalとして集計します。")
    case .stock:
      Section("購入済みの食品") {
        Picker("品目", selection: $draft.stockID) {
          Text("選んでください").tag("")
          ForEach(week.stock, id: \.ID) { item in
            Text(
              (week.lot(for: item.ID)?.Bought ?? "") + " " + item.Name + "　残り"
                + String(Double(week.Remaining[item.ID] ?? 0) / 1000) + item.Unit
            ).tag(item.ID)
          }
        }
        TextField("食べた量", text: $draft.portion).focused($activeField, equals: .portion)
          .keyboardType(.decimalPad)
        if let lot = week.lot(for: draft.stockID), !lot.PhotoID.isEmpty {
          Button("元のレシートを開く") { viewing = URL(string: API.endpoint + "?photo=" + lot.PhotoID) }
        }
      }
    case .new:
      Section("購入・用意した日") {
        DatePicker("購入日", selection: $draft.bought, displayedComponents: .date).onChange(
          of: draft.bought
        ) { _, _ in
          draft.billID = ""
          draft.separateBill = false
          draft.transferID = ""
          draft.existing = ""
          draft.distinct = false
        }
        TextField("購入時刻（未確認・例 12:30）", text: $draft.clock).focused($activeField, equals: .clock)
      }
      ForEach($draft.items) { $item in
        foodFields($item, estimates: week.Estimates)
      }
      Button("品目を追加") { draft.items.append(FoodDraft()) }
      payment(week, basket)
    }
  }
  private func foodFields(_ binding: Binding<FoodDraft>, estimates: [String: Int]) -> some View {
    @Binding var item: FoodDraft
    _item = binding
    return Section("品目") {
      TextField("料理・食品名", text: $item.name).focused($activeField, equals: .name(item.id))
        .accessibilityIdentifier("foodName")
        .onChange(of: item.name) { _, _ in item.applyEstimate(estimates) }
      TextField("品目金額（未確認）", text: $item.price).focused($activeField, equals: .price(item.id))
        .keyboardType(.numberPad)
      LabeledContent("単位") {
        TextField("個・食など", text: $item.unit).focused($activeField, equals: .unit(item.id))
          .multilineTextAlignment(.trailing)
          .accessibilityIdentifier("foodUnit")
      }
      LabeledContent("用意した量") {
        TextField("用意した量", text: $item.quantity).focused(
          $activeField, equals: .quantity(item.id)
        ).keyboardType(.decimalPad)
          .multilineTextAlignment(.trailing)
      }
      LabeledContent("今回食べた量") {
        TextField("食べた量", text: $item.eat).focused($activeField, equals: .eat(item.id))
          .keyboardType(.decimalPad).multilineTextAlignment(
            .trailing)
      }
      LabeledContent("1" + item.unit + "の概算kcal") {
        TextField("未確認", text: $item.kcal).focused($activeField, equals: .kcal(item.id))
          .keyboardType(.numberPad).multilineTextAlignment(
            .trailing
          ).accessibilityIdentifier("kcal")
      }
      if let n = FoodDraft.amount(item.eat), n == 0 {
        Text("後で食べた日に記録できます。").font(.footnote)
      } else if let kcal = item.item?.Kcal, let n = FoodDraft.amount(item.eat) {
        Text("今回の概算　" + String((kcal * n + 500) / 1000) + " kcal").font(.footnote)
      }
      if draft.items.count > 1 {
        Button("この品目を外す") {
          let target = item.id
          draft.items.removeAll { $0.id == target }
        }
      }
    }
  }
  @ViewBuilder private var referenceFields: some View {
    Toggle("共通CSVの明細を指定", isOn: $draft.useReference)
    if draft.useReference {
      Text("この購入だけの支払いに対応する明細を指定してください。複数の購入を含む請求総額は指定しないでください。").font(.caption)
      Picker("明細の種類", selection: $draft.csvKind) {
        Text("銀行").tag("bank")
        Text("カード引落").tag("card_payment")
      }
      TextField("取得元", text: $draft.csvSource).focused($activeField, equals: .csvSource)
        .textInputAutocapitalization(.never).autocorrectionDisabled()
      TextField("取引ID", text: $draft.transactionID).focused($activeField, equals: .transactionID)
        .textInputAutocapitalization(.never).autocorrectionDisabled()
    }
  }
  @ViewBuilder func payment(_ week: MealWeek, _ basket: Basket) -> some View {
    Section("支払い") {
      TextField("支払合計（円・空欄なら食事のみ）", text: $draft.total).focused($activeField, equals: .total)
        .keyboardType(.numberPad)
        .onChange(of: draft.total) { _, value in
          if value.isEmpty { draft.mealOnly = false }
          draft.existing = ""
          draft.distinct = false
        }
      if !draft.total.isEmpty {
        Toggle("支出を追加せず食事だけ記録", isOn: $draft.mealOnly)
        if draft.mealOnly { Text("支払合計は保存しません。品目ごとの金額は残ります。").font(.caption) }
      }
      if !draft.total.isEmpty && !draft.mealOnly {
        let matches = draft.matches(basket, week)
        if !matches.isEmpty {
          Text("同日同額の購入").font(.headline)
          Text("同じ購入を選ぶと支出を追加しません。判断できない場合は食事だけ記録できます。").font(.footnote)
          ForEach(matches) { option in
            if option.used {
              Text(option.label + "\n食事に関連付け済み").foregroundStyle(.secondary)
            } else {
              Button {
                draft.existing = option.id
                draft.distinct = false
              } label: {
                Label(
                  option.label,
                  systemImage: draft.existing == option.id ? "checkmark.circle.fill" : "circle"
                )
                .multilineTextAlignment(.leading)
              }.buttonStyle(.borderless)
            }
          }
          if draft.existing.isEmpty {
            Toggle("別の購入と確認しました", isOn: $draft.distinct)
          } else {
            Button("選択を解除して新しく登録") {
              draft.existing = ""
              draft.distinct = false
            }
          }
        }
        if draft.existing.isEmpty {
          Text(basket.hint(stamp(draft.bought))).font(.caption)
          Picker("支払方法", selection: $draft.method) {
            Text("即時払い").tag("debit")
            Text("カード").tag("card")
            Text("チャージ残高").tag("charge")
            Text("現金（ATM）").tag("atm")
          }.onChange(of: draft.method) { _, _ in
            draft.billID = ""
            draft.separateBill = false
            draft.transferID = ""
            draft.useReference = false
          }
          if draft.usesTransfer {
            transferFields(basket)
          } else {
            if draft.method == "card" { billFields(basket) }
            if !draft.usesBill {
              referenceFields
              let day = draft.method == "card" ? draft.payment.map(stamp) ?? "" : stamp(draft.bought)
              if basket.outsideForecast(day) {
                Text("支払日が予測期間外のため、この出金は予測残高に含みません。").font(.caption)
              }
            }
          }
        }
      }
    }
  }
  @ViewBuilder private func billFields(_ basket: Basket) -> some View {
    let bills = basket.bills(on: stamp(draft.bought))
    if !bills.isEmpty {
      Picker("カード請求", selection: $draft.billID) {
        Text("引落日を指定して新規登録").tag("")
        ForEach(bills, id: \.ID) { bill in
          Text(bill.label + " ・ 上限 " + yen(bill.Remaining)).tag(bill.ID)
        }
      }.onChange(of: draft.billID) { _, _ in
        draft.separateBill = false
        draft.useReference = false
      }
    }
    if draft.usesBill {
      if let bill = bills.first(where: { $0.ID == draft.billID }) {
        Text("今回の上限 " + yen(bill.Remaining))
        if let amount = Int(draft.total), amount > bill.Remaining {
          Text("上限を" + yen(amount - bill.Remaining) + "超えています。").foregroundStyle(.red)
        }
      }
      Text("請求総額を変えずに食費を内訳に加えます。").font(.caption)
    } else {
      if let payment = draft.payment {
        DatePicker("引落日", selection: Binding(get: { payment }, set: {
          draft.payment = $0
          draft.separateBill = false
        }), displayedComponents: .date)
      } else {
        Button("引落日を指定") { draft.payment = draft.bought }
      }
      if draft.overlapsBill(basket) {
        Toggle("同月の登録済み請求には含まれない", isOn: $draft.separateBill)
      }
    }
  }

  @ViewBuilder private func transferFields(_ basket: Basket) -> some View {
    let rows = basket.transfers(draft.method, on: stamp(draft.bought))
    if rows.isEmpty {
      Text("購入日以前のチャージまたはATM出金を入出金画面で登録してください。")
    } else {
      Picker("登録済みの出金", selection: $draft.transferID) {
        Text("選択してください").tag("")
        ForEach(rows, id: \.ID) { row in
          if let a = basket.Capacity?[row.ID] {
            Text(row.Date + " " + row.Category + " ・ 上限 " + yen(a.Remaining)).tag(row.ID)
          }
        }
      }
      if let a = basket.Capacity?[draft.transferID] {
        Text("今回の上限 " + yen(a.Remaining))
        if let amount = Int(draft.total), amount > a.Remaining {
          Text("上限を" + yen(amount - a.Remaining) + "超えています。").foregroundStyle(.red)
        }
      }
      Text("実際に使った出金を選んでください。口座から再度差し引きません。").font(.caption)
    }
  }

  private func servingLabel(_ meal: Serving, _ item: FoodItem) -> String {
    let amount = String(Double(meal.Units) / 1000) + item.Unit
    let kcal = item.Kcal.map { String(($0 * meal.Units + 500) / 1000) + " kcal（概算）" } ?? "未確認"
    return meal.Date + " " + meal.Slot + " " + amount + " " + kcal
  }

  @ViewBuilder func confirmation(_ request: MealRequest, _ review: MealReview) -> some View {
    if let id = request.Food.Remove?.first, let week,
      let meal = week.Days.flatMap({ $0.Meals }).first(where: { $0.ID == id })
    {
      Section("取り消す記録") {
        if meal.Skipped {
          Text(meal.Date + " " + meal.Slot + " ・ 食べなかった")
          Text("この区分は未記録に戻ります。食事を入力し直せます。")
        } else if let lot = week.lot(for: meal.ItemID),
          let item = lot.Items.first(where: { $0.ID == meal.ItemID })
        {
          Text(item.Name + " ・ " + servingLabel(meal, item))
          Text("購入日 " + lot.Bought + " " + lot.Clock)
          Text("食べた量を残量に戻します。購入、レシート写真、他の食事は残ります。")
        }
      }
    } else if let serving, let revised = request.Food.Meals.first,
      let item = week?.lot(for: serving.ItemID)?.Items.first(where: { $0.ID == serving.ItemID })
    {
      Section(item.Name) {
        Text("変更前　" + servingLabel(serving, item))
        Text("変更後　" + servingLabel(revised, item))
        Text("この食事だけを訂正します。購入日、支払額、写真は変わりません。")
      }
    } else if let correcting, let lot = request.Food.Lot,
      let updated = lot.Items.first(where: { $0.ID == correcting.ID })
    {
      Section(updated.Name + " ・ 1" + updated.Unit + "あたり") {
        Text("変更前　" + (correcting.Kcal.map { String($0) + " kcal" } ?? "未確認"))
        Text("変更後　" + (updated.Kcal.map { String($0) + " kcal" } ?? "未確認"))
        Text(lot.Bought + "に用意した同じ食品を食べた日すべてに反映します。食べた量と購入金額は変わりません。")
      }
    } else if let link = request.Food.Link, let week, let basket,
      let lot = week.Lots?.first(where: { $0.ID == link.LotID })
    {
      Section("購入との関連付け") {
        Text(lot.Bought + " " + lot.Clock)
        Text(lot.Items.map(\.Name).joined(separator: "・"))
        let options = basket.choices(use: lot.Bought, amount: nil, week: week)
        if !link.PreviousID.isEmpty {
          Text("変更前").font(.headline)
          Text(options.first { $0.id == link.PreviousID }?.label ?? "購入情報を確認できません。")
        }
        Text("変更後").font(.headline)
        if link.Unlink {
          Text("関連付けなし")
        } else {
          Text(options.first { $0.id == link.PurchaseID }?.label ?? "購入情報を確認できません。")
        }
        Text("食品と購入の関連付けだけを変更します。支出、明細の照合結果、食事の記録、写真はそのまま残ります。")
      }
    } else if let pairs = review.Pairs, !pairs.isEmpty {
      ForEach(pairs.indices, id: \.self) { i in
        let pair = pairs[i]
        let conflict = review.conflict(i, choices: decisions)
        Section("照合候補" + String(i + 1) + " / " + String(pairs.count)) {
          Text(pair.CSVSource + "　" + pair.CSV.summary)
          Text("予定　" + pair.Scheduled.summary)
          if let conflict {
            Text("候補" + String(conflict + 1) + "で選択済みです。変更するときは先にその選択を解除してください。").font(.caption)
          } else if !pair.CanLink {
            Text("日付・金額・確度や他の照合先を確認してください。この組は同じ支払いにできません。").font(.caption)
          }
          Picker("照合", selection: Binding(get: { decisions[i] ?? "" }, set: { decisions[i] = $0 }))
          {
            Text("未確認").tag("")
            if pair.CanLink && conflict == nil { Text("同じ支払い").tag("same") }
            Text("別の支払い").tag("distinct")
          }.pickerStyle(.segmented).accessibilityIdentifier("receiptPair" + String(i))
        }
      }
    } else {
      Section("食事") {
        if request.Food.Meals.isEmpty { Text("食品だけ登録し、食事は後で記録します。") }
        ForEach(request.Food.Meals, id: \.ID) { m in
          Text(m.Date + "　" + m.Slot)
          if m.Skipped {
            Text("食べなかった")
          } else if let item = (request.Food.Lot ?? week?.lot(for: m.ItemID))?.Items.first(where: {
            $0.ID == m.ItemID
          }) {
            Text(item.Name + "　" + String(Double(m.Units) / 1000) + item.Unit)
            Text(item.Kcal.map { String(($0 * m.Units + 500) / 1000) + " kcal（概算）" } ?? "未確認")
          }
        }
      }
      if let lot = request.Food.Lot {
        Section("購入・用意した食品") {
          Text(lot.Bought + " " + lot.Clock)
          ForEach(lot.Items, id: \.ID) { i in
            Text(
              i.Name + "　" + String(Double(i.Units) / 1000) + i.Unit + "　"
                + (lot.Prices?[i.ID].map { String($0) + "円" } ?? "金額未確認"))
          }
          if let p = request.Purchase {
            Text("支出合計　" + String(p.Purchase.Amount) + "円")
            if let matched = review.MatchedDebits?.first(where: {
              $0.Scheduled.ID == p.Purchase.PaymentID
            }) {
              Text("照合先　" + matched.CSVSource + "　" + matched.CSV.summary)
            }
            if let ref = request.Food.Reference {
              Text((ref.Kind == "bank" ? "銀行" : "カード引落") + " ・ " + ref.Source + " ・ " + ref.ID)
              if review.ReceiptReference == "released" {
                Text("照合の回答に合わせて、この指定を解除します。")
              } else if review.ReceiptReference == "matched" {
                Text("明細と照合しました。出金は1回だけ計上します。")
              } else if review.ReceiptReference == "pending" {
                Text("指定した確定明細とは未照合です。取引ID・取得元・種類・支払日・金額が一致したときに照合します。")
              } else {
                Text("指定した明細の照合状況は未確認です。")
              }
            }
            if !p.PaymentDate.isEmpty { Text("引落日　" + p.PaymentDate) }
            if p.SeparateBill { Text("同月の請求とは別に引き落とします。") }
            if let bill = basket?.BillOptions?.first(where: { $0.ID == p.Purchase.PaymentID }) {
              Text("登録済みの請求　" + bill.label)
              Text("請求総額を変えずに食費を内訳に加えます。")
            } else if p.Purchase.Method == "charge" || p.Purchase.Method == "atm" {
              if let row = basket?.Payments?.first(where: { $0.ID == p.Purchase.PaymentID }) {
                Text("登録済みの出金　" + row.Date + " " + row.Category)
              }
              Text("食費に計上し、口座から再度差し引きません。")
            } else if basket?.outsideForecast(p.PaymentDate.isEmpty ? lot.Bought : p.PaymentDate) == true {
              Text("支払日は予測期間外です。食費予算から差し引きますが、出金は予測残高に含みません。")
            }
          } else {
            if let basket, let week,
              let choice = draft.matches(basket, week).first(where: { $0.id == lot.PurchaseID })
            {
              Text("既存の購入に関連付けます。支出の追加なし")
              Text(choice.label)
            } else {
              Text("支出の追加なし")
            }
          }
        }
      }
    }
    if pending == nil {
      Button(request.Food.Remove == nil ? "訂正する" : "取り消さずに戻る") {
        Task { await discard(close: false) }
      }
    }
  }
  private func fetchOriginal() async throws -> Data {
    let data = try await API.photo(URL(string: API.endpoint + "?photo=" + route.photo)!)
    guard let decoded = UIImage(data: data) else { throw API.Issue("原本を開けませんでした。") }
    image = decoded
    return data
  }

  private func retryOriginal() async {
    guard !busy, image == nil, !route.photo.isEmpty else { return }
    busy = true
    defer { busy = false }
    do {
      // 手入力を残すため、再取得した画像で候補を作り直さない。
      _ = try await fetchOriginal()
      note = "原本を開きました。入力内容は変更していません。"
    } catch {
      note = "原本を開けませんでした。接続を確認して読み込み直してください。"
    }
  }

  func load() async {
    busy = true
    defer { busy = false }
    do {
      let w: MealWeek = try await API.request("meals?date=" + stamp(route.date))
      let b: Basket = try await API.request("purchases")
      guard b.Version == w.Version else { throw API.Issue("記録が更新されました。読み込み直してください。") }
      basket = b
      week = w
      if !route.photo.isEmpty {
        linked = w.Lots?.first { $0.PhotoID == route.photo }
        saved = linked != nil
        do {
          let data = try await fetchOriginal()
          if saved {
            note = "残っている食品は購入済みの一覧から選べます。"
            return
          }
          do {
            let read = try await Task.detached(priority: .userInitiated) {
              try ReceiptReading.recognize(data)
            }.value
            draft.fill(read, estimates: w.Estimates)
            note = read.reviewMessage
          } catch {
            note = ReceiptReading.recognitionFailure
          }
        } catch {
          note = "原本を開けませんでした。接続を確認して読み込み直してください。"
        }
      }
    } catch { warning = error.localizedDescription }
  }
  func discard(close: Bool) async {
    busy = true
    defer { busy = false }
    do {
      if let review, !review.ID.isEmpty {
        let _: Ack = try await API.request(
          "facts/discard", body: JSONEncoder().encode(["ID": review.ID]))
      }
      review = nil
      request = nil
      decisions = [:]
      warning = ""
      if close { dismiss() }
    } catch { warning = error.localizedDescription }
  }
  func submit(_ action: MealRequest? = nil) async {
    guard let week, let basket, !busy else { return }
    busy = true
    defer { busy = false }
    warning = ""
    do {
      if let review, !review.ID.isEmpty {
        let token =
          pending
          ?? Confirmation(ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
        pending = token
        let _: Ack = try await API.request("facts/confirm", body: JSONEncoder().encode(token))
        let linkChange = request?.Food.Link
        let removed = request?.Food.Remove != nil
        let revised = serving == nil ? nil : request?.Food.Meals.first
        serving = nil
        pending = nil
        self.review = nil
        request = nil
        correctionNotice = ""
        let edited = correcting != nil || revised != nil || removed
        correcting = nil
        saved = !edited
        note = "記録を保存しました。"
        if let linkChange {
          note = linkChange.Unlink ? "関連付けを解除しました。購入と食事は残っています。" : "購入に関連付けました。支出の追加はありません。"
          draft.eaten = route.date
        }
        do {
          self.week = try await API.request(
            "meals?date=" + stamp(edited ? route.date : draft.eaten))
          if linkChange != nil || edited {
            let refreshed: Basket = try await API.request("purchases")
            guard self.week?.Version == refreshed.Version else { throw API.Issue("記録が更新されました。") }
            self.basket = refreshed
            if removed {
              correctionNotice = "記録を取り消しました。"
            } else if let revised {
              correctionNotice = revised.Date + "の" + revised.Slot + "に食事を訂正しました。"
            } else if edited {
              correctionNotice = "概算kcalを更新しました。"
            }
            self.linked = self.week?.Lots?.first {
              !$0.PhotoID.isEmpty && $0.PhotoID == route.photo
            }
          }
        } catch {
          self.week = nil
          warning = "保存済みです。最新の集計を取得できませんでした。"
        }
        return
      }
      var payload: MealRequest
      if let serving {
        payload = try MealRequest.correctServing(
          week, id: serving.ID, date: stamp(revisedDate), slot: revisedSlot, amount: revisedAmount)
      } else if let correcting {
        payload = try MealRequest.correctEnergy(week, itemID: correcting.ID, text: revisedEnergy)
      } else {
        payload = try action ?? request ?? draft.build(week, basket)
      }
      if let review { payload.Decisions = try review.answers(decisions) }
      let result: MealReview = try await API.request(
        "facts/review", body: JSONEncoder().encode(payload))
      guard !result.ID.isEmpty || !(result.Pairs ?? []).isEmpty else {
        throw API.Issue("変更がありません。")
      }
      request = payload
      decisions = [:]
      review = result
    } catch let e as API.Issue {
      pending = nil
      warning = e.localizedDescription
    } catch { warning = pending == nil ? "通信できませんでした。再試行してください。" : "保存結果が不明です。同じ操作を再送してください。" }
  }
}
