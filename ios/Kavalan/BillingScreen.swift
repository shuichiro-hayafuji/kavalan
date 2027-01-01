import SwiftUI

struct BillingScreen: View {
  let basis: FactInput.Basis
  var recurring = false
  var serviceEnd: BudgetChat.ServiceEnd?
  var inputGrant: BudgetChat.Grant? = nil
  var correctionKey: String?
  var payCorrection: FactInput.PayCorrection?
  var onPaySaved: (() -> Void)?
  var directBill: Cash.Entry.InvoiceDetail?
  var invoice: WeeklyStatement.CardInvoice? = nil
  @State private var finding = false
  @State private var monthly = Monthly.Session()
  @State private var explanation = ""
  @State private var clarification: FactInput.SuggestedRule?
  @State private var sourceText = ""
  @State private var series: Billing.Recurrence?
  @Environment(\.dismiss) private var dismiss
  @State private var desk: Billing.Desk?
  @State private var drafts = [Billing.Draft]()
  @State private var input: Billing.Input?
  @State private var unresolved = [Billing.Purchase]()
  @State private var targets = [String: String]()
  @State private var incomes = [Billing.IncomeOverlap]()
  @State private var incomeChoices = [String: String]()
  @State private var pairs = [FactInput.Pair]()
  @State private var choices = [Int: String]()
  @State private var overlap: Billing.BundleOverlap?
  @State private var reuse = [String: String]()
  @State private var acceptedOverlap = ""
  @State private var review: Billing.Review?
  @State private var pending: FactInput.Token?
  @State private var saved: FactInput.Result?
  @State private var warning = ""
  @State private var stale = false
  @State private var busy = false
  var body: some View {
    NavigationStack {
      Form {
        if let saved {
          Section(finding ? "月額支出の判断を保存しました" : recurring ? "継続予定を反映しました" : "カード請求を反映しました") {
            SavedForecast(current: saved.Current)
          }
        } else if let review {
          ForEach(review.IncomeOverlaps ?? [], id: \.Token) { item in
            Text(item.Date + "　" + item.Category + "　" + (item.Choice == "skip" ? "単発だけを残す" : "別の入金として両方残す"))
          }
          if finding { MonthlyImpact(selected: monthly.selected, review: review) }
          if let diff = review.Single {
            Section("この回だけ変更 ・ 見込み") {
              Text(diff.Before.Category + "　利用日 " + diff.Before.Use)
              Text("変更前　" + diff.Before.Payment + "　" + yen(diff.Before.Yen))
              Text("変更後　" + diff.After.Payment + "　" + yen(diff.After.Yen)).bold()
              Text("通常額、周期、他の回は変わりません。").font(.footnote)
            }
            Section("利用日 → 決済日 ・ 見込み") {
              ForEach(
                (review.Schedule.Lines ?? []).filter {
                  $0.Key.dropLast(8) == diff.Before.Key.dropLast(8)
                }, id: \.Key
              ) { line in
                Text(line.Use + " → " + line.Payment + "　" + yen(line.Yen))
              }
            }
          } else if let rule = input?.Rules.first {
            RuleImpact(rule: rule, review: review)
          }
          if let invoice, let target = input?.Bills.first {
            Section("同じ引落月の再取り込み先です") { Text(invoice.Card + " → " + target.Card) }
          }
          if !finding { BundleHistoryView(items: review.Bundles) }
          BillingImpact(review: review, ruleID: input?.Rules.first?.ID ?? series?.id)
        } else if !incomes.isEmpty {
          IncomeMatching(items: incomes, decisions: $incomeChoices)
        } else if let overlap {
          Section("内訳と重なる支払いがあります") {
            if (overlap.Options ?? []).isEmpty {
              Text("支払元・金額・日付・繰り返し条件がすべて一致する予定は確認できませんでした。")
            } else {
              Text("既存の予定を使う内訳だけ選んでください。選ばない内訳は別の支払いとして追加します。")
            }
            Text("同じ支払いを選べない場合は入力に戻って保留にしてください。")
            ForEach(overlap.Options ?? [], id: \.self) { link in
              Toggle(link.Label, isOn: Binding(
                get: { reuse[link.Part] == link.Rule },
                set: { reuse[link.Part] = $0 ? link.Rule : nil }
              )).disabled(reuse[link.Part] != link.Rule && reuse.values.contains(link.Rule))
            }
            ForEach(overlap.Reasons.indices, id: \.self) { i in Text(overlap.Reasons[i]) }
          }
        } else if !pairs.isEmpty {
          PaymentMatching(pairs: pairs, choices: $choices)
        } else if !unresolved.isEmpty {
          assignments
        } else if let desk {
          if finding {
            MonthlyEditor(session: $monthly, analyze: analyze, analyzeCards: analyzeCards) {
              monthly = Monthly.Session()
              finding = false
              reset()
            }
          } else if recurring {
            RecurrenceEditor(
              desk: desk, start: basis.Start, series: $series, explanation: $explanation,
              clarification: $clarification, choose: { option in
                explanation = option.Text
                suggest(nil, replacement: option.Text)
              },
              sourceText: $sourceText, direct: correctionKey != nil || serviceEnd != nil, suggest: { suggest(nil) },
              suggestAI: inputGrant.map { grant in { suggest(grant) } },
              adjust: adjust
            ) {
              finding = true
              warning = ""
            }
          } else {
            editor(desk)
          }
        }
      }
      // 入力中のスクロール位置を引き継がず、確認内容を先頭から表示する。
      .id(overlap?.Token ?? review?.ID ?? incomes.first?.Token ?? series?.id)
      .scrollDismissesKeyboard(.interactively).disabled(busy || pending != nil || stale)
        .navigationTitle(finding ? "月額支出" : recurring ? "継続予定" : "カード請求")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) {
            Button(saved != nil ? "完了" : review == nil ? "閉じる" : "破棄") {
              if let review { discard(review, close: true) } else { dismiss() }
            }.disabled(busy || pending != nil)
          }
        }
        .interactiveDismissDisabled(busy || review != nil || pending != nil)
        .safeAreaInset(edge: .bottom) { actions }
        .task { if desk == nil { load() } }
    }
  }
  private var actions: some View {
    VStack {
      if busy { ProgressView() }
      if !warning.isEmpty { Text(warning).foregroundStyle(.red).font(.footnote) }
      if !busy && saved == nil {
        if stale {
          Button("閉じて最新の記録を取得") { dismiss() }
        } else if let review {
          if pending == nil {
            Button(finding ? "判断を訂正" : recurring ? "予定を訂正" : "請求を訂正") {
              discard(review, close: false)
            }
          }
          Button(pending == nil ? (finding ? "判断を保存" : recurring ? "予定を反映" : "請求を反映") : "反映結果を確認") {
            confirm(review)
          }
          .buttonStyle(
            .borderedProminent)
        } else if let overlap {
          Button("入力に戻って訂正する") { reset() }
          Button(reuse.isEmpty ? "すべて別の支払いとして試算する" : "選んだ予定を使って試算する") { previewMonthly(token: overlap.Token) }
        } else if finding {
          if !pairs.isEmpty { Button("判断に戻る") { reset() } }
          if monthly.report != nil {
            Button("判断と残高を確認") { previewMonthly() }.buttonStyle(.borderedProminent)
              .disabled(monthly.selected.isEmpty || choices.count != pairs.count)
          }
        } else if let desk {
          if input != nil { Button("入力に戻る") { reset() } }
          Button(recurring ? "予定と残高を確認" : "請求の差額と残高を確認") { preview(desk) }.buttonStyle(
            .borderedProminent
          )
          .disabled(
            (recurring ? series == nil : drafts.isEmpty && input?.Postpone == nil) || choices.count != pairs.count
              || incomes.contains { incomeChoices[$0.Token] == nil }
              || unresolved.contains { targets[$0.ID, default: ""].isEmpty })
        } else {
          Button("読み直す") { load() }
        }
      }
    }.frame(maxWidth: .infinity).padding(10).background(.regularMaterial)
  }
  @ViewBuilder private func editor(_ desk: Billing.Desk) -> some View {
    if let invoice {
      Section((invoice.Service == "myjcb" ? "MyJCB" : "アメックス") + "の確定請求 ・ 今回は未反映") {
        if let last = invoice.LastImport {
          Text(last.summary).font(.footnote).accessibilityIdentifier("previousImport")
        }
        Text(invoice.Card + "　" + invoice.Payment + "　" + yen(invoice.Amount))
        if invoice.Service == "myjcb" {
          Text(
            "支払明細 " + String(invoice.Count) + "件 ・ 利用日なし " + String(invoice.MissingUse)
              + "件 ・ 利用額なし " + String(invoice.MissingAmount) + "件"
          ).font(.footnote)
          if let pending = invoice.PendingPayment, pending > 0 {
            Text("要確認　Ｃリ \(pending)件は今回の支払額が空欄です。今回の請求には加算していません。今後の支払日と金額を確認してください。")
              .foregroundStyle(.orange)
          }
          if invoice.Changed > 0 {
            Text("支払方法変更 " + String(invoice.Changed) + "件は今回の請求額に含めていません。変更先の支払月を確認してください。").font(
              .footnote
            ).foregroundStyle(.orange)
          }
          if invoice.ScreenVerified {
            Text("会員画面と照合済み")
            Text("スキップ払い " + String(invoice.SkipCount) + "件 ・ 今回支払分 " + yen(invoice.SkipYen))
          } else {
            Text("CSVの合計と一致。会員画面との照合とスキップ払いの内訳は未確認です。").foregroundStyle(.orange)
          }
        } else {
          Text(
            "照合した明細 " + String(invoice.Count) + "件（返金 " + String(invoice.Refunds) + "件、前回分の入金 "
              + String(invoice.PriorPayments) + "件）"
          ).font(.footnote)
        }
        Text("請求総額を1件だけ反映します。カード名と登録済みの内訳を確認してください。").font(.footnote)
      }
      Section("取り込み先のカード") {
        if let card = drafts.first?.name {
          Text(invoice.Card + " → " + card)
          if invoice.Targets.count > 1 {
            Button("編集内容を破棄してカードを選び直す") {
              reset()
              drafts = []
            }
          }
        } else {
          Text("同じカードを登録済みなら、そのカードを選んでください。反映後は次回も同じ名前を使います。").font(.footnote)
          ForEach(invoice.Targets, id: \.Card) { target in
            Button(
              target.Card + (target.New ? "（新規登録）" : target.ExistingMonth ? "（請求を更新）" : "（登録済み）")
            ) {
              drafts = [
                Billing.Draft(
                  card: target.Card, payment: invoice.Payment, total: invoice.Amount, desk: desk)
              ]
            }
          }
        }
      }
    } else if directBill == nil {
      if drafts.isEmpty {
        ForEach(desk.CardPurchases ?? [], id: \.ID) { p in
          let bills = desk.destinations(p)
          if !bills.isEmpty {
            PostponeEditor(purchase: p, bills: bills) { move in
              preview(desk, postponing: move)
            }
          }
        }
      }
      Section("更新する請求を選択") {
        Text("カード別に、引落月ごとの総額を入力します。複数月をまとめて反映できます。").font(.footnote)
        Button("請求を追加") { drafts.append(.init(nil, date: basis.Start)) }
        #if DEBUG && targetEnvironment(simulator)
          if drafts.isEmpty && (desk.Bills ?? []).isEmpty && basis.Start == "2032-03-15" {
            Button("架空の2か月分を入力") {
              drafts = ["2032-06-18", "2032-07-18"].enumerated().map { i, day in
                var d = Billing.Draft(nil, date: day)
                d.name = "デモカード"
                d.amount = i == 0 ? "6100" : "4321"
                d.confirmed = i == 0
                return d
              }
            }
          }
        #endif
        ForEach((desk.Bills ?? []).sorted { $0.Payment < $1.Payment }) { bill in
          VStack(alignment: .leading) {
            Button(bill.label) { drafts.append(.init(bill, date: bill.Payment)) }
              .disabled(drafts.contains { $0.original == bill.id })
            Text(desk.BillHistory?[bill.id]?.summary(bill.Amount) ?? "前回の記録なし")
              .font(.caption).foregroundStyle(.secondary)
          }
        }
      }
    }
    ForEach($drafts) { $draft in
      BillEditor(draft: $draft, desk: desk, importing: invoice != nil, direct: directBill != nil) {
        drafts.removeAll { $0.id == draft.id }
      }
    }
  }
  @ViewBuilder private var assignments: some View {
    ForEach(unresolved, id: \.ID) { p in
      Section("個別の購入と照合") {
        Text(p.Use + "　" + p.Label + "　" + yen(p.Amount))
        Text("現在の引落予定　" + p.Payment)
        Picker("支払い", selection: Binding(get: { targets[p.ID] ?? "" }, set: { targets[p.ID] = $0 }))
        {
          Text("未選択").tag("")
          Text("個別に支払う").tag("separate")
          ForEach((input?.Bills ?? []).filter { $0.Payment >= p.Use }) { b in
            Text(b.label).tag(b.id)
          }
        }
      }
    }
  }
  private func reset() {
    input = nil
    incomes = []
    incomeChoices = [:]
    unresolved = []
    targets = [:]
    overlap = nil
    reuse = [:]
    acceptedOverlap = ""
    pairs = []
    choices = [:]
    review = nil
    warning = ""
  }
  private func run(_ action: @escaping @MainActor () async throws -> Void) {
    guard !busy else { return }
    busy = true
    warning = ""
    Task {
      defer { busy = false }
      do { try await action() } catch let e as API.Issue {
        pending = nil
        warning = e.localizedDescription
        stale = e.conflict
      } catch { warning = pending == nil ? "接続を確認してもう一度お試しください。" : "結果を確認できません。同じ操作を再試行してください。" }
    }
  }
  private func load() {
    run {
      let data: Billing.Desk = try await API.request("schedule")
      guard data.Version == basis.Version else { throw API.Issue("記録が更新されました。", conflict: true) }
      if let end = serviceEnd {
        guard end.Version == data.Version, end.Question.isEmpty,
          let rule = data.Rules?.first(where: { $0.ID == end.RuleID }),
          rule.Category == end.Category, rule.Yen < 0, rule.Last.isEmpty, rule.First <= end.Last
        else { throw API.Issue("継続予定を確認できません。最新の家計で再試算してください。", conflict: true) }
        var draft = Billing.Recurrence(rule, start: basis.Start)
        draft.last = end.Last
        series = draft
        sourceText = "予算相談での仮定　" + end.Category + "を" + end.Last + "まで利用。実際の最終利用日を確認してください。"
      }
      if let target = directBill {
        guard
          let bill = data.Bills?.first(where: {
            $0.Card == target.Card && $0.Payment == target.Payment && $0.Amount == target.Total
          })
        else { throw API.Issue("請求が変わりました。資金繰りを開き直してください。", conflict: true) }
        drafts = [.init(bill, date: bill.Payment)]
      }
      if let key = correctionKey {
        guard let line = data.Lines?.first(where: { $0.Key == key }),
          let rule = data.Rules?.first(where: { $0.ID == String(key.dropLast(8)) }),
          !line.Review, line.Covered == 0
        else { throw API.Issue("この回は訂正できません。資金繰りを開き直してください。", conflict: true) }
        sourceText =
          line.Category + "　利用日 " + line.Use + "\n変更前 " + line.Payment + "　" + yen(line.Yen)
        var draft = Billing.Recurrence(rule, start: basis.Start)
        draft.singleKey = key
        draft.singlePayment = line.Payment
        draft.singleAmount = String(line.Yen.magnitude)
        if let pay = payCorrection {
          guard pay.Before == line.Yen, pay.Payment == line.Payment, pay.Use == line.Use, line.Yen > 0 else {
            throw API.Issue("入金予定を確認できません。説明から候補を作り直してください。", conflict: true)
          }
          draft.singleAmount = String(pay.Amount)
          sourceText += "\n入力した手取り　" + yen(pay.Amount)
        }
        series = draft
      }
      if let invoice, !invoice.Preferred.isEmpty {
        drafts = [
          Billing.Draft(
            card: invoice.Preferred, payment: invoice.Payment, total: invoice.Amount, desk: data)
        ]
      }
      desk = data
    }
  }
  private struct ProposedChange: Decodable {
    let Rule: Billing.Rule?
    let Before, After: Billing.Line?
    let Question: String
  }
  private func adjust(_ key: String, _ text: String) {
    run {
      let body = try JSONEncoder().encode(["Version": basis.Version, "Key": key, "Text": text])
      let proposal: ProposedChange = try await API.request("facts/adjustment-input", body: body)
      guard let rule = proposal.Rule, let a = proposal.Before, let b = proposal.After else {
        throw API.Issue(proposal.Question)
      }
      sourceText = text + "\n利用日 " + a.Use + "\n変更前 " + a.Payment + "　" + yen(a.Yen)
      sourceText += "\n当初の候補 " + b.Payment + "　" + yen(b.Yen)
      var draft = Billing.Recurrence(rule, start: basis.Start)
      draft.singleKey = a.Key
      draft.singlePayment = b.Payment
      draft.singleAmount = String(b.Yen.magnitude)
      series = draft
    }
  }
  private func suggest(_ grant: BudgetChat.Grant?, replacement: String? = nil) {
    let text = replacement ?? explanation
    clarification = nil
    run {
      let candidate = try await FactInput.recurring(text, version: basis.Version, grant: grant)
      if let options = candidate.Options, !options.isEmpty {
        clarification = candidate
        return
      }
      guard candidate.Question.isEmpty else { throw API.Issue(candidate.Question) }
      if !candidate.ExistingID.isEmpty {
        guard let rule = desk?.Rules?.first(where: { $0.ID == candidate.ExistingID }) else {
          throw API.Issue("継続予定を再読み込みしてください。", conflict: true)
        }
        var draft = Billing.Recurrence(rule, start: basis.Start)
        draft.last = candidate.Last
        sourceText = text
        series = draft
        return
      }
      var draft = Billing.Recurrence(nil, start: candidate.First)
      draft.last = candidate.Last
      draft.category = candidate.Category
      draft.every = candidate.Every
      if !candidate.Card.isEmpty {
        draft.card = candidate.Card
        draft.later = candidate.MonthsLater
        draft.day = candidate.PaymentDay
      }
      draft.amount = String(candidate.Yen)
      draft.byMonth = candidate.ByMonth?.mapValues { String($0) } ?? [:]
      sourceText = text
      series = draft
    }
  }
  private func analyzeCards(_ urls: [URL], _ service: String, _ source: String, _ index: Int?) {
    run {
      if !urls.isEmpty {
        monthly.pending = try await Monthly.selectedFiles(
          urls, replacing: index, in: monthly.pending)
      }
      monthly = try await Monthly.analyzeCards(basis.Version, service, source, monthly.pending)
    }
  }
  private func analyze(_ url: URL?, _ sample: String) {
    run {
      let csv: String
      if let url { csv = try await Statement.read(url) } else { csv = sample }
      let result = try await Monthly.analyze(basis.Version, csv)
      monthly = Monthly.Session(
        csv: csv, report: result, drafts: (result.Candidates ?? []).map(Monthly.Draft.init))
    }
  }
  private func previewMonthly(token: String? = nil) {
    guard let report = monthly.report else { return }
    run {
      var request = try Monthly.request(report, monthly.csv, monthly.drafts)
      request.OverlapToken = token ?? acceptedOverlap
      request.Reuse = reuse
      request.Decisions = pairs.indices.map { pairs[$0].decision(choices[$0] ?? "") }
      let r = try await request.preview()
      overlap = r.Overlap
      if overlap != nil { reuse = [:]; return }
      acceptedOverlap = request.OverlapToken
      if let matches = r.Pairs, !matches.isEmpty {
        pairs = matches
        choices = [:]
      } else if r.ID.isEmpty {
        warning = "変更はありません。"
      } else {
        review = r
      }
    }
  }
  private func preview(_ desk: Billing.Desk, postponing: Billing.Postponement? = nil) {
    run {
      var request: Billing.Input
      if let postponing {
        request = Billing.Input(Postpone: postponing, Version: desk.Version, Bills: [])
      } else {
        request = try input ?? series?.input(desk) ?? Billing.input(desk, drafts)
      }
      if let invoice {
        request.StatementKey = invoice.StatementKey
        request.InvoiceSource = .init(
          Service: invoice.Service, Alias: invoice.Card, Payment: invoice.Payment)
      }
      if !unresolved.isEmpty {
        request.Assignments = unresolved.map {
          Billing.Assignment(PurchaseID: $0.ID, Target: targets[$0.ID] ?? "")
        }
      }
      request.Decisions = pairs.indices.map { pairs[$0].decision(choices[$0] ?? "") }
      request.IncomeChoices = incomeChoices
      let r = try await request.preview()
      incomes = []
      if let items = r.IncomeOverlaps, items.contains(where: { $0.Choice.isEmpty }) {
        input = request
        incomes = items
        incomeChoices = [:]
      } else if let purchases = r.Unresolved, !purchases.isEmpty {
        input = request
        unresolved = purchases
      } else if let matches = r.Pairs, !matches.isEmpty {
        input = request
        unresolved = []
        pairs = matches
        choices = [:]
      } else if r.ID.isEmpty {
        warning = "変更はありません。"
      } else {
        input = request
        review = r
      }
    }
  }
  private func discard(_ r: Billing.Review, close: Bool) {
    run {
      try await FactInput.discard(id: r.ID)
      reset()
      if close { dismiss() }
    }
  }
  private func confirm(_ r: Billing.Review) {
    run {
      let token =
        pending ?? FactInput.Token(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString)
      pending = token
      saved = try await FactInput.confirm(token)
      onPaySaved?()
      pending = nil
      reset()
    }
  }
}

private struct BillEditor: View {
  @Binding var draft: Billing.Draft
  let desk: Billing.Desk
  let importing: Bool
  let direct: Bool
  let remove: () -> Void
  var body: some View {
    Section(draft.original == nil ? "追加" : "更新") {
      TextField("カード名", text: $draft.name).disabled(importing || draft.original != nil)
      LabeledContent("引落日") {
        TextField("YYYY-MM-DD", text: $draft.date).keyboardType(.numbersAndPunctuation)
      }
      LabeledContent("請求総額") {
        TextField("円", text: $draft.amount).keyboardType(.numberPad).accessibilityIdentifier(
          "billAmount")
      }
      Toggle("確定済み", isOn: $draft.confirmed).disabled(importing)
      let lines = (desk.Lines ?? []).filter {
        !$0.Card.isEmpty && $0.Card == draft.name
          && ($0.Use <= draft.date || draft.included[$0.Key] != nil)
      }
      if !lines.isEmpty {
        DisclosureGroup("継続利用・スキップ払いの内訳") {
          Text("この請求に含む金額を入力します。空欄は未確認、0円は別払いです。").font(.footnote)
          ForEach(lines, id: \.Key) { line in
            VStack(alignment: .leading) {
              Text(line.Use + "　" + line.Category + "　" + yen(-line.Yen))
              Text("引落予定 " + line.Payment + " ・ 登録済み " + yen(line.Covered)).font(.caption)
              TextField(
                "含む金額（円）",
                text: Binding(
                  get: { draft.included[line.Key] ?? "" }, set: { draft.included[line.Key] = $0 })
              ).keyboardType(.numberPad).textFieldStyle(.roundedBorder)
            }
          }
        }
      }
      if !importing && !direct { Button("更新対象から外す", role: .destructive, action: remove) }
    }.onChange(of: draft.name) { _, _ in draft.included = [:] }
  }
}

private struct PostponeEditor: View {
  let purchase: Billing.Purchase
  let bills: [Billing.Bill]
  let preview: (Billing.Postponement) -> Void
  @State private var fee = ""
  var body: some View {
    Section {
      DisclosureGroup("支払月を延期　" + purchase.Label + "　" + yen(purchase.Amount)) {
        Text(purchase.Use + " 利用 ・ 現在の引落 " + purchase.Payment)
        Text("同じカードの見込み請求の間で購入額を移します。利用月の予算は変わりません。カード会社への手続きは行いません。").font(.footnote)
        TextField("追加手数料（なしは0円）", text: $fee).keyboardType(.numberPad)
          .accessibilityIdentifier("postponeFee")
        ForEach(bills) { bill in
          Button(bill.Card + "　" + bill.Payment + "への延期を確認") {
            guard let n = Int(fee) else { return }
            preview(.init(PurchaseID: purchase.ID, From: purchase.PaymentID, To: bill.id, Fee: n))
          }.disabled(!(0...999_999_999).contains(Int(fee) ?? -1))
        }
      }
    }
  }
}

private struct PostponeComparison: View {
  let impact: Billing.Timing
  let payment: String
  @State private var planned = true
  var body: some View {
    let c = planned ? impact.Planned : impact.Required
    Section("延期前後の資金繰り") {
      Picker("支出の範囲", selection: $planned) {
        Text("予算込み").tag(true)
        Text("必須支出のみ").tag(false)
      }.pickerStyle(.segmented)
      Text(c.first).bold()
      Text(impact.Through + " までに必要な追加手取り")
      Text(yen(c.Current.Total) + " → " + yen(c.Proposed.Total)).bold()
      if impact.Matched {
        Text("銀行明細との照合も含むため、延期だけの効果は表示していません。")
      } else {
        if let windows = c.Relief, !windows.isEmpty {
          ForEach(windows, id: \.Start) { window in
            Text(window.summary(relativeTo: "延期前"))
          }
        } else {
          Text("必要な手取りの累計が減る日はありません。")
        }
        if let increase = c.FirstIncrease {
          Text(increase.summary("延期前")).foregroundStyle(.orange)
        }
        if let free = c.WithoutFee {
          Text("追加手数料なしで延期した場合").bold()
          LabeledContent("必要な手取り", value: yen(free.Total))
          LabeledContent("最初の不足日", value: free.deadline)
          Text("手数料による必要額の増加　" + yen(c.Proposed.Total - free.Total))
        }
      }
      if c.DebitFirstGap > 0 {
        Text(payment + " に引落が入金より先なら " + yen(c.DebitFirstGap) + " 不足します。").foregroundStyle(.orange)
      }
      Text("日末残高で比較します。見込み入金を含み、未確認の入出金は除きます。").font(.footnote)
    }
  }
}

struct BillingImpact: View {
  let review: Billing.Review
  var ruleID: String? = nil
  var body: some View {
    MatchedPayments(pairs: (review.MatchedIncome ?? []) + (review.MatchedDebits ?? []))
    if let move = review.Postponed {
      Section("支払月の変更案") {
        Text(move.Label + "　" + move.Use + " 利用　" + yen(move.Amount))
        Text(move.Before + " → " + move.After)
        Text("変更先の追加手数料　" + yen(move.Fee))
        Text("家計の見込みだけを更新します。").font(.footnote)
      }
      if let impact = move.Impact {
        PostponeComparison(impact: impact, payment: move.After)
      }
    }
    ForEach(review.BillDifferences ?? [], id: \.After.id) { delta in
      Section(delta.After.Card + "　" + String(delta.After.Payment.prefix(7)) + "　請求額の差額 " + (delta.Delta > 0 ? "+" : "") + yen(delta.Delta)) {
        Text("前　" + (delta.Before?.label ?? "未登録"))
        Text("後　" + delta.After.label)
        if let fee = delta.ReleasedFee {
          Text("以前の延期手数料の見込み（" + yen(fee) + "）を内訳から外します。変更後の総額はそのまま使います。")
        }
      }
    }
    ForEach(review.Assigned ?? [], id: \.ID) { p in Text("請求に含める　" + p.Label + "　" + yen(p.Amount))
    }
    ForEach(
      (review.Schedule.Lines ?? []).filter {
        !$0.Card.isEmpty && (ruleID == nil || String($0.Key.dropLast(8)) == ruleID)
      }, id: \.Key
    ) { line in
      Section(line.Use + "　" + line.Category) {
        Text(line.Card + " ・ 請求に含む " + yen(line.Covered))
        ForEach(review.InvoicePayments?[line.Key] ?? [], id: \.Payment) { item in
          Text(item.Payment + " 引落　" + yen(item.Amount) + (item.Confirmed ? "（確定）" : "（見込み）"))
        }
        if line.Review {
          Text(line.Payment + " 要確認　" + yen(-line.Remaining) + "は追加の出金に含めていません。").foregroundStyle(.orange)
        } else if line.Remaining != 0 {
          Text("別払い　" + line.Payment + "　" + yen(-line.Remaining))
        }
      }
    }
    ForEach(review.Changes ?? [], id: \.ID) { c in
      Section("入出金の変更") {
        if let old = c.Before { Text("前　" + old.label) }
        if let new = c.After { Text("後　" + new.label) } else { Text("個別の予定から除外") }
      }
    }
    let dates = (review.Changes ?? []).flatMap { [$0.Before?.Date, $0.After?.Date] }.compactMap {
      $0
    }
    if review.Postponed != nil {
      Text("以下の残高と補填期限は予算込みです。").font(.footnote)
    }
    let actualDates = (review.MatchedIncome ?? []).map { $0.CSV.Date }
    ForecastImpact(
      dates: Set(dates + actualDates).sorted(), before: review.Before, after: review.After)
  }
}

private struct IncomeMatching: View {
  let items: [Billing.IncomeOverlap]
  @Binding var decisions: [String: String]
  var body: some View {
    Section("同じ日に単発の入金があります") {
      Text("単発の記録は残ります。重複する場合は、その月の継続入金だけを休止します。")
    }
    ForEach(items, id: \.Token) { item in
      Section(item.Date + "　" + item.Category + "（" + item.Month + "分）") {
        Text("継続　" + yen(item.Yen) + " ・ 見込み")
        ForEach(item.Existing.indices, id: \.self) { i in
          let entry = item.Existing[i]
          Text("単発　" + yen(entry.Yen) + (entry.Confirmed ? " ・ 確定" : " ・ 見込み"))
          if entry.Included { Text("残高反映済み") }
          if entry.Linked { Text("銀行照合済み") }
        }
        if item.CanSkip {
          option("単発だけを残す", item, "skip")
        } else {
          Text("同じ入金なら反映を中止し、継続予定と銀行の照合を確認してください。")
        }
        option("別の入金として両方残す", item, "distinct")
      }
    }
  }
  private func option(_ title: String, _ item: Billing.IncomeOverlap, _ value: String) -> some View {
    Button {
      decisions[item.Token] = value
    } label: {
      HStack {
        Text(title)
        if decisions[item.Token] == value { Image(systemName: "checkmark") }
      }
    }
    .accessibilityLabel(title)
    .accessibilityAddTraits(decisions[item.Token] == value ? .isSelected : [])
  }
}
