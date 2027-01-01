import SwiftUI

struct PurchaseScreen: View {
  @Environment(\.dismiss) private var dismiss
  @State private var book: PurchaseBook?
  @State private var periodKey = ""
  @State private var draft: PurchaseBook.Draft?
  @State private var policy: Basket.Budget?
  @State private var note = ""
  @State private var scope = ""
  @State private var start = Date()
  @State private var end = Date()
  @State private var pause = false
  @State private var selectedWindow: PurchaseBook.Window?
  @State private var intake: PurchaseBook.Intake?
  @State private var review: PurchaseBook.Review?
  @State private var pairs = [FactInput.Pair]()
  @State private var choices = [Int: String]()
  @State private var pending: FactInput.Token?
  @State private var busy = false
  @State private var message = ""
  @State private var refresh = false
  private var editing: Bool { draft != nil || policy != nil }

  var body: some View {
    NavigationStack {
      Form {
        if let book {
          if let review, let intake {
            PurchaseImpact(review: review, intake: intake, book: book)
          } else if !pairs.isEmpty {
            PaymentMatching(pairs: pairs, choices: $choices)
          } else if let value = draft {
            PurchaseForm(
              book: book,
              draft: Binding(
                get: { draft ?? value },
                set: { if draft?.id == value.id { draft = $0 } }
              ))
          } else if let policy {
            policyEditor(book, policy)
          } else {
            overview(book)
          }
        }
      }.disabled(busy || pending != nil || refresh).scrollDismissesKeyboard(.interactively)
        .navigationTitle("購入実績と予算残").navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) {
            Button(review != nil ? "破棄" : editing ? "一覧へ" : "閉じる") {
              if let review {
                discard(review, leave: true)
              } else if editing {
                clear()
              } else {
                dismiss()
              }
            }.disabled(busy || pending != nil)
          }
        }
        .interactiveDismissDisabled(busy || pending != nil || review != nil)
        .safeAreaInset(edge: .bottom) { actions }
        .task { if book == nil { load() } }
    }
  }
  private func choose(
    _ book: PurchaseBook, _ b: Basket.Budget, _ mode: String, _ w: PurchaseBook.Window? = nil
  ) {
    message = ""
    scope = mode
    selectedWindow = w
    pause = w?.Pause ?? false
    start =
      TransferDraft.date(w?.Start ?? max(book.Periods.first?.Start ?? b.Start, b.Start)) ?? Date()
    end = TransferDraft.date(w?.End ?? min(book.Periods.last?.End ?? b.End, b.End)) ?? Date()
    note =
      mode == "window"
      ? (w?.Text ?? "")
      : mode == "default" ? (book.DefaultPolicies?[b.Category] ?? "") : (book.Policies?[b.ID] ?? "")
  }
  @ViewBuilder private func policyEditor(_ book: PurchaseBook, _ b: Basket.Budget) -> some View {
    Section(b.Category + " ・ " + b.Start + " 〜 " + b.End) {
      Picker("適用範囲", selection: Binding(get: { scope }, set: { choose(book, b, $0) })) {
        Text("この予算期間").tag("")
        Text("全期間共通").tag("default")
        Text("日付を指定").tag("window")
      }
      ForEach(book.windows(b), id: \.Start) { w in
        Button(w.label + "を編集") { choose(book, b, "window", w) }
      }
      if scope == "window" {
        if let selectedWindow {
          Text(selectedWindow.Start + "〜" + selectedWindow.End)
          Button("別の期間を追加") { choose(book, b, "window") }
        } else {
          DatePicker("開始日", selection: $start, displayedComponents: .date)
          DatePicker("終了日", selection: $end, displayedComponents: .date)
        }
        Toggle("この間は方針を休止", isOn: $pause)
      }
      if !pause { TextField("支出方針", text: $note, axis: .vertical).lineLimit(3...8) }
      Text("日付指定、この予算期間、全期間共通の順で優先します。休止が終わると元の方針に戻ります。500文字まで。空欄で解除します。").font(.footnote)
    }
  }
  @ViewBuilder private func overview(_ book: PurchaseBook) -> some View {
    Section {
      Picker("利用期間", selection: $periodKey) {
        ForEach(book.Periods, id: \.Start) { p in Text(p.label).tag(p.Start) }
      }.accessibilityIdentifier("purchasePeriod")
      if let p = book.Periods.first(where: { $0.Start == periodKey }) {
        LabeledContent("確定入金", value: p.IncomeCount > 0 ? yen(p.Income) : "登録なし")
        LabeledContent("購入実績", value: p.PurchaseCount > 0 ? yen(p.Purchases) : "登録なし")
        if let net = p.recordedNet {
          LabeledContent("登録分の差引", value: yen(net))
        } else {
          Text("購入の登録がないため、実際の支出額は分かりません。").font(.footnote)
        }
        Text("未取得の明細と見込み入金は含みません。引落・チャージ・ATM出金は購入に重ねません。").font(.footnote)
        Button("購入を記録する") {
          message = ""
          draft = PurchaseBook.Draft(book, period: p)
        }
      }
    }
    if let p = book.Periods.first(where: { $0.Start == periodKey }) {
      Section("費目別の予算残") {
        ForEach(book.budgets(p), id: \.ID) { b in
          VStack(alignment: .leading, spacing: 6) {
            LabeledContent(b.Category, value: yen(b.Limit - b.Spent)).foregroundStyle(
              b.Spent > b.Limit ? Color.red : .primary)
            Text("利用 " + yen(b.Spent) + " ／ 予算 " + yen(b.Limit)).font(.footnote)
            if let text = book.Policies?[b.ID] ?? book.DefaultPolicies?[b.Category] {
              Text(text).font(.callout)
            }
            ForEach(book.windows(b), id: \.Start) { w in Text(w.label).font(.footnote) }
            Button(b.Category + "の方針を編集") {
              message = ""
              policy = b
              choose(book, b, "")
            }.buttonStyle(.borderless)
          }
        }
      }
      if let cards = p.Cards {
        Section("カード利用と引落") {
          LabeledContent("期間中の利用", value: yen(cards.Used))
          LabeledContent("うち次期以降の引落", value: yen(cards.Later)).font(.footnote)
          LabeledContent("期間中の引落", value: yen(cards.Due))
          LabeledContent("うち前期以前の利用", value: yen(cards.Earlier)).font(.footnote)
          Text("登録した購入分だけを表示します。購入実績には利用日に一度だけ含めます。").font(.caption)
          DisclosureGroup("利用日と引落日を確認") {
            ForEach(cards.Items, id: \.ID) { item in
              VStack(alignment: .leading, spacing: 4) {
                LabeledContent(item.Label, value: yen(item.Amount))
                Text(item.detail).font(.footnote)
                let other = p.contains(item.Use) ? item.Payment : item.Use
                if !p.contains(other), let target = book.Periods.first(where: { $0.contains(other) }) {
                  Button(p.contains(item.Use) ? "引落期間を見る" : "利用期間を見る") {
                    periodKey = target.Start
                  }.buttonStyle(.borderless)
                }
              }
            }
          }.id(p.Start)
        }
      }
      Section("購入履歴 ・ 選んで訂正") {
        let records = (book.Purchases ?? []).filter { p.contains($0.Use) }.sorted {
          $0.Use > $1.Use
        }
        if records.isEmpty { Text("この期間の購入は未登録です。") }
        ForEach(records, id: \.ID) { item in
          Button {
            message = ""
            draft = PurchaseBook.Draft(book, period: p, record: item)
          } label: {
            VStack(alignment: .leading) {
              Text(item.Use + "　" + item.Label + "　" + yen(item.Amount))
              Text(
                (book.budget(item.BudgetID)?.Category ?? "") + " ・ "
                  + (PurchaseBook.methods[item.Method] ?? "")
              ).font(.footnote)
              if let f = book.source(item.PaymentID) { Text("出金　" + f.label).font(.caption) }
            }
          }.accessibilityIdentifier("purchaseEntry")
        }
      }
    }
  }
  private var actions: some View {
    VStack {
      if busy { ProgressView() }
      if !message.isEmpty { Text(message).font(.footnote) }
      if !busy {
        if refresh || book == nil {
          Button("最新の記録を取得") { load() }
        } else if let review {
          if pending == nil { Button("入力を訂正") { discard(review, leave: false) } }
          Button(pending == nil ? "変更を反映" : "反映結果を確認") { confirm(review) }.buttonStyle(
            .borderedProminent)
        } else if editing {
          if !pairs.isEmpty {
            Button("入力に戻る") { resetTrial() }
          } else if draft?.original != nil {
            Button("購入の取消を確認", role: .destructive) { preview(remove: true) }
          }
          Button("変更内容を確認") { preview(remove: false) }.buttonStyle(.borderedProminent).disabled(
            pairs.count != choices.count)
        }
      }
    }.frame(maxWidth: .infinity).padding(10).background(.regularMaterial)
  }
  private func run(_ action: @escaping @MainActor () async throws -> Void) {
    guard !busy else { return }
    busy = true
    message = ""
    Task {
      defer { busy = false }
      do { try await action() } catch let e as API.Issue {
        pending = nil
        message = e.localizedDescription
        refresh = e.conflict
      } catch { message = pending == nil ? "取得できません。接続を確認してください。" : "結果を確認できません。同じ操作を再試行してください。" }
    }
  }
  private func resetTrial() {
    intake = nil
    review = nil
    pairs = []
    choices = [:]
    message = ""
  }
  private func clear() {
    resetTrial()
    draft = nil
    policy = nil
    note = ""
  }
  private func load() {
    run {
      let data: PurchaseBook = try await API.request("purchases")
      if periodKey.isEmpty {
        periodKey = data.Periods.first { $0.contains(data.ForecastStart) }?.Start ?? ""
      }
      if !data.Periods.contains(where: { $0.Start == periodKey }) {
        periodKey = data.Periods.first?.Start ?? ""
      }
      book = data
      refresh = false
      clear()
    }
  }
  private func preview(remove: Bool) {
    guard let book else { return }
    run {
      var request: PurchaseBook.Intake
      if let intake, !pairs.isEmpty {
        request = intake
      } else if let policy {
        if scope == "window" && selectedWindow == nil {
          let a = stamp(start)
          let z = stamp(end)
          guard a <= z, a <= policy.End, z >= policy.Start, a >= (book.Periods.first?.Start ?? ""),
            z <= (book.Periods.last?.End ?? ""),
            !(book.PolicyWindows ?? []).contains(where: {
              $0.Category == policy.Category && $0.Start <= z && $0.End >= a
            })
          else { throw API.Issue("予算期間と重なる日付を選んでください。登録済みの期間は一覧から編集できます。") }
          if !pause && note.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            throw API.Issue("期間中の方針を入力してください。")
          }
        }
        guard note.unicodeScalars.count <= 500 else { throw API.Issue("方針は500文字以内で入力してください。") }
        request = PurchaseBook.Intake(
          Version: book.Version,
          Policy: .init(
            BudgetID: policy.ID, Text: pause ? "" : note, Scope: scope,
            Start: scope == "window" ? stamp(start) : "", End: scope == "window" ? stamp(end) : "",
            Pause: pause))
      } else if let draft {
        request = try draft.request(book, remove: remove)
      } else {
        return
      }
      request.Decisions = pairs.indices.map { pairs[$0].decision(choices[$0] ?? "") }
      let r = try await request.preview()
      if let matches = r.Pairs, !matches.isEmpty {
        intake = request
        pairs = matches
        choices = [:]
      } else if r.ID.isEmpty {
        message = "変更はありません。"
      } else {
        intake = request
        review = r
      }
    }
  }
  private func discard(_ r: PurchaseBook.Review, leave: Bool) {
    run {
      try await FactInput.discard(id: r.ID)
      if leave { clear() } else { resetTrial() }
    }
  }
  private func confirm(_ r: PurchaseBook.Review) {
    run {
      let token =
        pending ?? FactInput.Token(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString)
      pending = token
      _ = try await FactInput.confirm(token)
      pending = nil
      if let item = intake?.Purchase?.Purchase {
        periodKey = book?.Periods.first { $0.contains(item.Use) }?.Start ?? periodKey
      }
      clear()
      refresh = true
      do {
        let data: PurchaseBook = try await API.request("purchases")
        book = data
        refresh = false
        message = "反映しました。"
      } catch { message = "保存済みです。最新の記録を取得してください。" }
    }
  }
}

private struct PurchaseForm: View {
  let book: PurchaseBook
  @Binding var draft: PurchaseBook.Draft
  var body: some View {
    Section(draft.original == nil ? "購入を追加" : "購入を訂正") {
      TextField("品名", text: $draft.label)
      LabeledContent("購入日") {
        TextField("YYYY-MM-DD", text: Binding(
          get: { draft.use }, set: { draft.changeUse($0, in: book) }
        )).keyboardType(.numbersAndPunctuation).accessibilityIdentifier("purchaseUse")
      }
      LabeledContent("金額") { TextField("円", text: $draft.amount).keyboardType(.numberPad) }
      Picker("費目", selection: $draft.budget) {
        Text("選択してください").tag("")
        ForEach(
          (book.Budgets ?? []).filter { $0.Start <= draft.use && draft.use <= $0.End }, id: \.ID
        ) { b in
          Text(b.Category + " ・ 残り " + yen(b.Limit - b.Spent)).tag(b.ID)
        }
      }
      #if DEBUG && targetEnvironment(simulator)
        if draft.original == nil && draft.use == "2032-03-15" {
          Button("架空のカード購入を入力") {
            draft.label = "見本のタオル"
            draft.amount = "1770"
            draft.budget = "home"
            draft.method = "card"
            draft.payment = ""
            draft.date = "2032-04-21"
          }
        }
      #endif
    }
    Section("口座の出金") {
      Picker("支払方法", selection: $draft.method) {
        ForEach(["debit", "card", "charge", "atm"], id: \.self) { key in
          Text(PurchaseBook.methods[key] ?? key).tag(key)
        }
      }
      let eligible = draft.eligible(book)
      let canAdd = draft.method == "debit" || draft.method == "card"
      Picker("対応する出金", selection: $draft.payment) {
        Text(canAdd ? "購入専用に作成" : "登録済みから選択").tag("")
        if !draft.payment.isEmpty && !eligible.contains(where: { book.paymentKey($0.ID) == draft.payment }) {
          Text(book.matchedBill(draft.payment) == nil ? "登録時の出金" : "登録時の銀行明細を維持").tag(draft.payment)
        }
        ForEach(eligible, id: \.ID) { f in Text(draft.paymentLabel(book, f)).tag(book.paymentKey(f.ID)) }
      }
      if let source = book.source(draft.payment) { Text(source.label).font(.footnote) }
      if !draft.payment.isEmpty, let a = draft.allocation(book, draft.payment) {
        Text("ほかの割当 " + yen(a.Assigned))
        Text("今回の上限 " + yen(a.Remaining)).bold()
        if let amount = Int(draft.amount), amount > a.Remaining {
          Text("上限を" + yen(amount - a.Remaining) + "超えています。").foregroundStyle(.red)
        }
        Text("今回の購入を除いて計算しています。上限は手元の残高とは異なります。").font(.caption)
      }
      if !canAdd { Text("チャージまたはATMの出金を先に入出金として登録し、ここで選んでください。").font(.footnote) }
      if draft.payment.isEmpty && draft.method == "card" {
        LabeledContent("引落日") {
          TextField("YYYY-MM-DD", text: $draft.date).keyboardType(.numbersAndPunctuation)
        }
        if draft.hasBill(book) { Toggle("同月の請求には含まない", isOn: $draft.separate) }
      }
      if draft.same(book) { Toggle("同日同額の記録とは別の購入", isOn: $draft.distinct) }
    }
    .onChange(of: draft.method) { _, _ in
      draft.payment = ""
      reset()
    }
    .onChange(of: draft.payment) { _, _ in reset() }
    .onChange(of: draft.date) { _, _ in reset() }
    .onChange(of: draft.amount) { _, _ in reset() }
  }
  private func reset() {
    draft.separate = false
    draft.distinct = false
  }
}

private struct PurchaseImpact: View {
  let review: PurchaseBook.Review
  let intake: PurchaseBook.Intake
  let book: PurchaseBook
  var body: some View {
    if let policy = intake.Policy {
      Section((book.budget(policy.BudgetID)?.Category ?? "") + "の方針") {
        Text(policy.label)
        Text("変更前　" + (review.BeforePolicy.isEmpty ? "未設定" : review.BeforePolicy))
        Text("変更後　" + (review.AfterPolicy.isEmpty ? "解除" : review.AfterPolicy))
      }
    }
    if let change = intake.Purchase, let before = review.BeforeLedger,
      let after = review.AfterLedger
    {
      let item = change.Purchase
      let old = before.Purchases?.first { $0.ID == item.ID }
      Section(change.Remove ? "購入を取り消します" : old == nil ? "購入を追加します" : "購入を訂正します") {
        if let old { detail("前", old, before) }
        if !change.Remove { detail("後", item, after) }
        if change.Remove { Text("購入専用の出金も取り消します。明細や請求から選んだ出金は残ります。").font(.footnote) }
      }
      Section("利用期間の予算残") {
        ForEach(
          (after.Budgets ?? []).filter { $0.ID == item.BudgetID || $0.ID == old?.BudgetID },
          id: \.ID
        ) { b in
          if let prior = before.budget(b.ID) {
            Text(
              b.Start + "　" + b.Category + "　" + yen(prior.Limit - prior.Spent) + " → "
                + yen(b.Limit - b.Spent))
          }
        }
      }
      Section("購入実績とカード引落") {
        ForEach(review.affectedPeriods(item.ID), id: \.after.Start) { change in
          VStack(alignment: .leading, spacing: 4) {
            Text(change.after.label).font(.footnote)
            Text(change.purchases)
            Text(change.debits)
          }
        }
        Text("引落は登録したカード購入分だけです。購入実績には利用日に一度だけ含めます。").font(.footnote)
      }
      let dates = [
        old.flatMap { before.source($0.PaymentID)?.Date }, after.source(item.PaymentID)?.Date,
        item.Use, old?.Use,
      ].compactMap { $0 }
      ForecastImpact(dates: Set(dates).sorted(), before: review.Before, after: review.After)
    }
  }
  @ViewBuilder private func detail(_ prefix: String, _ p: Basket.Purchase, _ ledger: PurchaseBook)
    -> some View
  {
    Text(prefix + "　" + p.Use + "　" + p.Label + "　" + yen(p.Amount))
    Text(
      (ledger.budget(p.BudgetID)?.Category ?? "") + " ・ " + (PurchaseBook.methods[p.Method] ?? ""))
    if let event = ledger.source(p.PaymentID) { Text("出金　" + event.label).font(.footnote) }
  }
}
