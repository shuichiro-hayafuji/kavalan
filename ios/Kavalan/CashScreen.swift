import SwiftUI

struct CashNotice: View {
  @Environment(\.scenePhase) private var phase
  let mealsOpen: Bool
  let chatOpen: Bool
  let updatePending: () -> Void
  let enterFacts: () -> Void
  let consultBudget: (() -> Void)?
  @State private var show = false
  @State private var cash: Cash?
  @State private var failed = false
  @State private var reload = UUID()
  var body: some View {
    Button {
      if cash != nil { show = true } else if failed { reload = UUID() }
    } label: {
      HStack {
        VStack(alignment: .leading, spacing: 3) {
          if let cash {
            Text(cash.InputNotice?.BalanceOnly == true ? "資金繰り" : "資金繰り ・ 予算込み").font(.caption)
            Text(cash.alert).font(.subheadline.bold())
            if let notice = cash.InputNotice { Text(notice.Detail).font(.caption) }
            if cash.RequiredAlerts.firstDate != nil {
              Text("必須支出のみ ・ " + cash.RequiredAlerts.text).font(.caption)
            }
            if !cash.excluded(true).isEmpty {
              Text("計算対象外 " + String(cash.excluded(true).count) + "件").font(.caption)
            }
          } else {
            Text(failed ? "資金繰りを取得できません。再読み込み" : "資金繰りを確認中…")
          }
        }
        Spacer()
        Image(systemName: failed ? "arrow.clockwise" : "chevron.right")
      }
      .padding(12).background(
        cash?.PlannedAlerts.firstDate == nil && cash?.WithoutIncome?.Planned.notice == nil
          && cash?.CardRisk?.notice == nil
          ? Color.teal.opacity(0.09) : Color.orange.opacity(0.14),
        in: RoundedRectangle(cornerRadius: 14))
    }.buttonStyle(.plain).accessibilityIdentifier("cashNotice")
      .task(
        id: LoadKey(active: phase == .active && !mealsOpen && !chatOpen && !show, token: reload)
      ) {
        guard phase == .active && !mealsOpen && !chatOpen && !show else { return }
        failed = false
        do {
          let fresh = try await Cash.load()
          if !Task.isCancelled { cash = fresh }
        } catch {
          if !Task.isCancelled {
            cash = nil
            failed = true
          }
        }
      }
      .sheet(isPresented: $show) { if let cash { CashScreen(initial: cash) } }
    if let notice = cash?.InputNotice {
      HStack {
        if notice.CheckFacts {
          Button("入出金を追加", action: enterFacts).accessibilityIdentifier("addForecastFacts")
        }
        if notice.CheckBudgets, let consultBudget {
          Button("生活費を相談", action: consultBudget).accessibilityIdentifier("discussLivingCosts")
        }
      }.buttonStyle(.bordered)
    }
    if let pending = cash?.Pending {
      Button(action: updatePending) {
        VStack(alignment: .leading, spacing: 4) {
          Label("残高に含めていない予定を確認", systemImage: "calendar.badge.exclamationmark")
            .font(.subheadline.bold())
          Text(pending.text).font(.footnote)
        }.frame(maxWidth: .infinity, alignment: .leading)
      }.accessibilityIdentifier("homePending")
    }
  }
  private struct LoadKey: Equatable {
    let active: Bool
    let token: UUID
  }
}

struct CashScreen: View {
  @Environment(\.dismiss) private var dismiss
  @Environment(\.scenePhase) private var phase
  @State private var cash: Cash
  @State private var pendingReturn = UUID()
  @State private var pendingTarget: FactInput.PendingTarget?
  @State private var planned = true
  @State private var selected: String
  @State private var message = ""
  @State private var funding = false
  @State private var loading = false
  @State private var retry = UUID()
  init(initial: Cash) {
    _cash = State(initialValue: initial)
    let risk =
      initial.PlannedAlerts.firstDate ?? initial.WithoutIncome?.Planned.FirstExtra?.Date ?? initial
      .WithoutIncome?.Planned.FirstDebit?.Date ?? initial.start
    _selected = State(
      initialValue: initial.PlannedFunding.Periods.first { $0.contains(risk) }?.Start
        ?? initial.start)
  }
  var report: Cash.Report { planned ? cash.Planned : cash.Required }
  var plan: Cash.Plan { planned ? cash.PlannedFunding : cash.RequiredFunding }
  var body: some View {
    NavigationStack {
      List {
        if !message.isEmpty { Text(message).foregroundStyle(.red) }
        Section {
          Picker("見通し", selection: $planned) {
            Text("必須支出のみ").tag(false)
            Text("予算込み").tag(true)
          }.pickerStyle(.segmented)
          LabeledContent("基準残高", value: yen(cash.Balance.Yen))
          Text(cash.Balance.AsOf + "　" + cash.Balance.Source).font(.caption)
          Text((API.ownerBuild ? "本人用の記録" : "架空の記録") + " ・ 見込みの入金を含みます。未確認の予定は除いています。").font(.footnote)
          if planned { BudgetGapNotice(gaps: cash.BudgetGaps) }
          Picker("期間", selection: $selected) {
            ForEach(plan.Periods, id: \.Start) { p in
              Text(p.label).tag(p.Start)
            }
          }.accessibilityIdentifier("cashPeriod")
          if let p = plan.Periods.first(where: { $0.Start == selected }) {
            LabeledContent("期末残高", value: yen(p.Closing)).font(.headline)
            LabeledContent("最初の不足日", value: p.FirstGap.isEmpty ? "なし" : p.FirstGap)
            LabeledContent(
              "最大不足額",
              value: yen(p.MaxGap)
                + (p.WorstDate.isEmpty ? "" : " ・ " + p.WorstDate))
            LabeledContent("追加で必要な手取り", value: yen(p.Additional))
          }
          if let risk = cash.CardRisk {
            NavigationLink("未確認分を別払いにした場合（" + String(risk.Charges.count) + "件）") {
              FundingComparisonScreen(
                risk: risk, impact: planned ? risk.Planned : risk.Required, planned: planned)
            }.accessibilityIdentifier("cardComparison")
          }
          if let expenses = cash.AwaitingExpenses {
            NavigationLink("確認待ちの支出を含めた場合（" + String(expenses.Items.count) + "件）") {
              FundingComparisonScreen(
                expenses: expenses, impact: planned ? expenses.Planned : expenses.Required, planned: planned)
            }.accessibilityIdentifier("expenseComparison")
          } else if cash.AwaitingUnavailable == true {
            Text("確認待ちの支出を含めた場合の試算ができません。登録額を確認してください。")
          }
          if let comparison = cash.WithoutIncome {
            NavigationLink("見込み入金を除いた場合（" + String(comparison.Count) + "件）") {
              FundingComparisonScreen(
                impact: planned ? comparison.Planned : comparison.Required, planned: planned)
            }.accessibilityIdentifier("incomeComparison")
          }
          NavigationLink("期間別の不足と未確認") {
            CashPeriods(editPending: editPending, cash: cash, planned: planned) { retry = UUID() }
          }.accessibilityIdentifier("cashPeriods")
          NavigationLink("期末・月末・給与日前を比較") { BalanceDates(cash: cash) }
          Button("副業と支払いを試算") { funding = true }.disabled(loading || !message.isEmpty)
        }
        if let p = plan.Periods.first(where: { $0.Start == selected }) {
          let alerts = planned ? cash.PlannedAlerts : cash.RequiredAlerts
          if alerts.firstDate != nil {
            Section("最初の不足と出金順の注意 ・ 全期間") {
              if let gap = alerts.FirstClosing { link(gap) }
              if let debit = alerts.FirstDebit, debit.Date != alerts.FirstClosing?.Date {
                link(debit)
              }
            }
          }
          Section("補填期限 ・ 全期間") {
            DisclosureGroup("必要な手取り　" + yen(plan.Total)) {
              if plan.Total == 0 { Text("日末残高を基準にすると、追加の入金は不要です。") }
              ForEach(plan.Deadlines ?? [], id: \.Date) { d in
                if let row = report.Days.first(where: { $0.Date == d.Date }) {
                  NavigationLink {
                    CashBreakdown(editPending: editPending, cash: cash, day: row, planned: planned) { retry = UUID() }
                  } label: {
                    VStack(alignment: .leading) {
                      LabeledContent(d.Date + " まで", value: yen(d.Additional))
                      Text("累計 " + yen(d.Cumulative)).font(.caption)
                    }
                  }.accessibilityIdentifier("deadline-" + d.Date)
                }
              }
            }
            Text("日末の不足を基に算出し、前に示した金額は重ねて数えません。出金が先なら事前に入金が必要です。").font(.footnote)
            ForEach(plan.DebitRisks ?? [], id: \.Date) { d in
              if let row = report.Days.first(where: { $0.Date == d.Date }) { link(row) }
            }
          }
          Section("残高の根拠") {
            let excluded = cash.excluded(planned)
            NavigationLink("計算対象外　" + String(excluded.count) + "件") {
              List {
                if excluded.isEmpty {
                  Text("対象外の項目はありません。")
                } else {
                  CashLines(rows: excluded, dates: true, editPending: editPending)
                }
              }.navigationTitle("計算対象外")
            }
            NavigationLink("予算と利用実績") {
              List((cash.Budgets ?? []).filter { $0.Start <= p.End && $0.End >= p.Start }, id: \.ID)
              { b in
                Section(b.Category) {
                  Text(b.Start + " 〜 " + b.End)
                  LabeledContent("予算", value: yen(b.Limit))
                  LabeledContent("利用済み", value: yen(b.Spent))
                  LabeledContent(
                    b.Spent > b.Limit ? "超過" : "残り", value: yen(abs(b.Limit - b.Spent)))
                  Text(
                    b.Mode == "hold" ? "初日または基準日に残額を確保（支払日未定）" : b.Mode == "daily" ? "残額を日割り" : b.Mode == "dated" ? b.Payment + " に一括" : "支払日未定")
                }
              }.navigationTitle("予算と利用実績")
            }
          }
          Section("日末残高 ・ 補填前") {
            ForEach(report.Days.filter { p.contains($0.Date) }, id: \.Date) { day in link(day) }
          }
        }
      }.navigationTitle("資金繰り").navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) { Button("閉じる") { dismiss() } }
          ToolbarItem(placement: .primaryAction) {
            Button("再読み込み") { retry = UUID() }.disabled(loading)
          }
        }
        .sheet(item: $pendingTarget, onDismiss: { pendingReturn = UUID() }) { target in
          FactScreen(pendingTarget: target)
        }
        .sheet(isPresented: $funding) { FundingScreen(cash: cash) }
        .task(id: Refresh(active: phase == .active && !funding, token: retry)) {
          guard phase == .active && !funding else { return }
          loading = true
          defer { if !Task.isCancelled { loading = false } }
          do {
            let updated = try await Cash.load()
            guard !Task.isCancelled else { return }
            if !updated.PlannedFunding.Periods.contains(where: { $0.Start == selected }) {
              selected = updated.start
            }
            cash = updated
            message = ""
          } catch { if !Task.isCancelled { message = "更新できませんでした。前回取得した値を表示しています。" } }
        }
    }.id(pendingReturn)
  }
  private var editPending: (String) -> Void {
    let version = cash.Version
    return { id in pendingTarget = FactInput.PendingTarget(id: id, version: version) }
  }
  private struct Refresh: Equatable {
    let active: Bool
    let token: UUID
  }
  func link(_ day: Cash.Row) -> some View {
    NavigationLink {
      CashBreakdown(editPending: editPending, cash: cash, day: day, planned: planned) { retry = UUID() }
    } label: {
      VStack(alignment: .leading) {
        LabeledContent(day.Date, value: yen(day.Closing))
        if let warning = day.warning { Text(warning).font(.caption).foregroundStyle(.orange) }
      }
    }.accessibilityIdentifier("cash-" + day.Date)
  }
}

private struct CashPeriods: View {
  let editPending: (String) -> Void
  let cash: Cash
  let planned: Bool
  let refresh: () -> Void

  var body: some View {
    let undated = cash.excluded(planned).filter { $0.Date.isEmpty }
    List {
      Section {
        Text("見込みの入金を含む補填前の残高です。金額未確認と確認待ちの予定は含みません。追加手取りは前の期間までに補った分を除きます。")
          .font(.footnote)
        if !undated.isEmpty {
          DisclosureGroup("日付未定 ・ 全期間の計算対象外　" + String(undated.count) + "件") {
            CashLines(rows: undated, dates: false, editPending: editPending)
          }.accessibilityIdentifier("periodUndated")
        }
      } header: {
        Text(planned ? "予算込み" : "必須支出のみ")
      }
      ForEach(cash.periodReviews(planned), id: \.period.Start) { review in
        let p = review.period
        Section {
          DisclosureGroup {
            if let balance = cash.PeriodBalances?[p.Start], balance.End == p.End {
              PeriodBalanceRows(balance: balance, planned: planned)
              let sources = balance.sources(planned)
              if !sources.isEmpty {
                NavigationLink("費目別の内訳") {
                  PeriodSources(sources: sources, cash: cash, planned: planned,
                                editPending: editPending, refresh: refresh)
                }.accessibilityIdentifier("periodSources-" + p.Start)
              }
            }
            LabeledContent("追加で必要な手取り", value: yen(p.Additional))
            if p.MaxGap > 0 {
              LabeledContent("最大不足額", value: yen(p.MaxGap) + " ・ " + p.WorstDate)
            }
            if review.days.isEmpty { Text("反映分では不足なし") }
            ForEach(review.days, id: \.Date) { day in
              NavigationLink {
                CashBreakdown(editPending: editPending, cash: cash, day: day, planned: planned, refresh: refresh)
              } label: {
                VStack(alignment: .leading, spacing: 4) {
                  LabeledContent(day.Date, value: yen(day.Closing))
                  if let warning = day.warning {
                    Text(warning).font(.caption).foregroundStyle(.orange)
                  }
                  let names = review.unknown(day)
                  if !names.isEmpty {
                    Text("金額未確認 ・ " + names.joined(separator: "、")).font(.caption)
                  }
                  let waiting = review.awaitingNames(day)
                  if !waiting.isEmpty {
                    Text("確認待ち ・ " + waiting.joined(separator: "、")).font(.caption)
                  }
                }
              }.accessibilityIdentifier("periodDay-" + day.Date)
            }
          } label: {
            VStack(alignment: .leading, spacing: 5) {
              Text(p.label).font(.headline)
              LabeledContent("期末残高") {
                Text(yen(p.Closing)).monospacedDigit()
                  .foregroundStyle(p.Closing < 0 ? Color.red : Color.primary)
              }
              Text(review.summary).font(.caption)
            }
          }
        }
      }
    }.navigationTitle("期間別の不足と未確認").navigationBarTitleDisplayMode(.inline)
  }
}

private struct CashBreakdown: View {
  let editPending: (String) -> Void
  private struct Target: Identifiable {
    let id: UUID = UUID()
    var key: String?
    var bill: Cash.Entry.InvoiceDetail?
  }
  @Environment(\.dismiss) private var dismiss
  @State private var target: Target?
  let cash: Cash
  let day: Cash.Row
  let planned: Bool
  let refresh: () -> Void
  private func amount(_ title: String, value: String) -> some View {
    LabeledContent(title, value: value)
      .accessibilityElement(children: .ignore)
      .accessibilityLabel(Text(verbatim: title + "　" + value))
  }
  var body: some View {
    List {
      if let impact = cash.Impact[day.Date] {
        let entries = cash.included(day.Date, planned)
        let prior = planned ? impact.PlannedPrior : impact.RequiredPrior
        Section(planned ? "予算込み ・ 補填前" : "必須支出のみ ・ 補填前") {
          amount(
            day.Date == cash.start ? "基準残高" : "前日末残高",
            value: yen(planned ? impact.PlannedOpening : impact.RequiredOpening))
          amount("当日の入金", value: yen(impact.Income))
          amount("当日の必須支出", value: yen(impact.Expense))
          CashLines(
            rows: entries.filter { !$0.Budget }, dates: false,
            correct: { target = Target(key: $0) }, editBill: { target = Target(bill: $0) })
          if planned {
            amount("当日予算を引く前", value: yen(impact.BeforeAllocation))
            amount("当日の予算合計", value: yen(impact.Allocation))
            CashLines(rows: entries.filter { $0.Budget }, dates: false)
          }
          amount("日末残高", value: yen(day.Closing)).bold()
        }
        if day.Closing < 0 {
          Section("補填の計算") {
            amount("日末の不足額", value: yen(-day.Closing))
            amount("前日までの必要額累計", value: yen(prior))
            amount("この日までの追加手取り", value: yen(day.Additional)).bold()
            Text("前日までの必要額をすべて補えたと仮定し、さらに必要な分を示しています。入金予定には加えていません。").font(.footnote)
          }
        }
        if day.DebitFirstGap > 0 {
          Text("出金が先なら" + yen(day.DebitFirstGap) + "不足（補填前）").foregroundStyle(.orange)
        }
        let excluded = cash.excluded(planned).filter { $0.Date == day.Date }
        if !excluded.isEmpty { Section("当日の計算対象外") { CashLines(rows: excluded, dates: false, editPending: editPending) } }
      }
    }.navigationTitle(day.Date)
      .sheet(
        item: $target,
        onDismiss: {
          dismiss()
          refresh()
        }
      ) { item in
        let basis = FactInput.Basis(
          Version: cash.Version, Start: cash.start, End: cash.end,
          Balance: .init(
            AsOf: cash.Balance.AsOf, Source: cash.Balance.Source, Yen: cash.Balance.Yen), Items: nil
        )
        BillingScreen(
          basis: basis, recurring: item.key != nil, correctionKey: item.key, directBill: item.bill)
      }
  }
}

private struct CashLines: View {
  let rows: [Cash.Entry]
  let dates: Bool
  var correct: ((String) -> Void)?
  var editBill: ((Cash.Entry.InvoiceDetail) -> Void)?
  var editPending: ((String) -> Void)?
  var body: some View {
    ForEach(rows.indices, id: \.self) { i in
      let e = rows[i]
      VStack(alignment: .leading) {
        LabeledContent(e.Category, value: e.Yen.map { ($0 > 0 ? "+" : "") + yen($0) } ?? "金額未確認")
        Text(
          (dates ? (e.Date.isEmpty ? "日付未定" : e.Date) + "　" : "") + e.status
            + (e.Source.isEmpty ? "" : " ・ " + e.Source)
        ).font(.caption)
        if let editPending, let id = e.PendingID {
          Button("この予定を補う") { editPending(id) }.buttonStyle(.bordered)
            .accessibilityLabel(e.Category + "の予定を補う")
        }
        if let bill = e.Invoice {
          let pending = bill.PendingPayment ?? 0
          DisclosureGroup(bill.Card + "の請求内訳" + (pending > 0 ? "（要確認）" : "")) {
            VStack(alignment: .leading, spacing: 10) {
              Text("請求総額 " + yen(bill.Total))
              if pending > 0 {
                Text("MyJCBのＣリ\(pending)件は今回の支払額が空欄です。今後の支払日と金額は未確認です。")
              }
              if let confirmed = bill.Confirmed {
                Text(bill.Payment + (confirmed ? " 引落（確定）" : " 引落（見込み）"))
              }
              Text(bill.Previous?.summary(bill.Total) ?? "前回の記録なし")
              if let editBill {
                Button("この請求を訂正") { editBill(bill) }.buttonStyle(.bordered)
                  .accessibilityLabel(bill.Card + "の請求を訂正")
              }
              ForEach(bill.Items.indices, id: \.self) { index in
                let item = bill.Items[index]
                VStack(alignment: .leading) {
                  Text(item.Use + " " + item.Label).bold()
                  Text("今回の請求分 " + yen(item.Included))
                  if item.OtherBills > 0 { Text("他の請求分 " + yen(item.OtherBills)) }
                  if item.Remaining > 0 {
                    Text(item.Payment + " 残り " + yen(item.Remaining))
                    Text(item.Reason.isEmpty ? "別途計上" : item.Reason)
                  }
                }
              }
              if let fee = bill.PostponementFee {
                Text("うち延期手数料の見込み " + yen(fee))
              }
              Text("うち内訳未登録 " + yen(bill.Unassigned))
            }.font(.footnote)
          }
        }
        if let correct, let key = e.CorrectionKey {
          Button("この回を訂正") { correct(key) }.buttonStyle(.bordered)
            .accessibilityLabel(e.Category + "のこの回を訂正")
        }
      }
    }
  }
}
struct FundingPeriods: View {
  let plan: Cash.Plan
  var body: some View {
    ForEach(plan.Periods, id: \.Start) { p in
      DisclosureGroup(p.label) {
        LabeledContent("期末残高", value: yen(p.Closing))
        LabeledContent("最初の不足日", value: p.FirstGap.isEmpty ? "なし" : p.FirstGap)
        LabeledContent("最大不足額", value: yen(p.MaxGap))
        if !p.WorstDate.isEmpty { LabeledContent("最大不足日", value: p.WorstDate) }
        LabeledContent("追加必要額", value: yen(p.Additional))
        LabeledContent("累計必要額", value: yen(p.Cumulative))
      }
    }
  }
}

struct Deadlines: View {
  let plan: Cash.Plan
  var body: some View {
    if plan.Total == 0 { Text("日末残高を基準にすると、追加の入金は不要です。") }
    ForEach(plan.Deadlines ?? [], id: \.Date) { d in
      VStack(alignment: .leading) {
        LabeledContent(d.Date + " まで", value: yen(d.Additional))
        Text("累計 " + yen(d.Cumulative)).font(.caption)
      }
    }
  }
}

struct TrialCheck: View {
  let plan: FundingPreview
  let apply: (FundingPreview) -> Void
  @State private var busy = false
  @State private var error = ""
  var body: some View {
    if let net = plan.HeldTrial {
      VStack(alignment: .leading, spacing: 8) {
        Text(plan.AvailableFrom + " の " + yen(net) + "は同日同額の入金と重なる可能性があり、加算していません。")
        Button("別の収入として再試算") {
          busy = true
          Task {
            defer { busy = false }
            do { apply(try await plan.confirmDistinct()) } catch {
              self.error = error.localizedDescription
            }
          }
        }.buttonStyle(.bordered).disabled(busy)
        if !error.isEmpty { Text(error).foregroundStyle(.red) }
      }
    }
  }
}

private struct PendingCardOptions: View {
  let risk: Cash.CardRiskInfo
  @Binding var separateCards: Bool
  @Binding var scope: CardMonth?
  var body: some View {
    let rows = risk.Charges.filter { !separateCards || scope == nil || $0.scope == scope }
    Section("カード請求への反映が未確認の利用分") {
      Toggle("未確認分を別払いにする", isOn: $separateCards)
      if separateCards {
        Picker("別払いの対象", selection: $scope) {
          Text("すべてのカード・引落月").tag(nil as CardMonth?)
          ForEach(risk.scopes, id: \.self) { value in
            Text(value.label).tag(Optional(value))
          }
        }.pickerStyle(.menu).accessibilityIdentifier("pendingScope")
      }
      DisclosureGroup(String(rows.count) + "件 ・ 計" + yen(rows.reduce(0) { $0 + $1.Amount })) {
        ForEach(rows.indices, id: \.self) { i in
          let c = rows[i]
          VStack(alignment: .leading) {
            LabeledContent(c.Card + " ・ " + c.Category, value: yen(c.Amount))
            Text(c.Use + " 利用 → " + c.Payment + " 引落予定").font(.caption)
          }
        }
      }
      Text("オンにすると各引落予定日に残額を一度ずつ加算します。").font(.footnote)
    }
  }
}

private struct FundingScreen: View {
  let cash: Cash
  @Environment(\.dismiss) private var dismiss
  @State private var drafts = [TransferDraft]()
  @State private var income = [IncomeDraft]()
  @State private var excludeAll = false
  @State private var includeExpenses = false
  @State private var separateCards = false
  @State private var scope: CardMonth?
  @State private var available: Date?
  @State private var trial = ""
  @State private var busy = false
  @State private var message = ""
  @State private var trialDraft: BudgetChat.TrialDraft?
  @State private var saved = false
  @State private var result: FundingPreview?
  var body: some View {
    NavigationStack {
      Form {
        if let result {
          Text("試算のみです。入金の登録やカードの手続きは行いません。")
          Button("条件を変更") { self.result = nil }
          TrialCheck(plan: result) { self.result = $0 }
          if let summary = result.trialSummary { Text(summary) }
          if let draft = result.DelayIncome, draft.Version == cash.Version {
            Button("入金日の訂正候補を確認") { trialDraft = draft }
          }
          if let draft = result.TrialIncome, draft.Version == cash.Version {
            Button("副業の入金候補を確認") { trialDraft = draft }
          }
          if let summary = result.pendingSummary { Text(summary) }
          if result.ExcludeEstimatedIncome { Text(result.exclusionSummary) }
          Text(result.comparisonSummary).bold()
          FundingExclusions(result: result)
          if !result.AvailableFrom.isEmpty {
            Section("入金できる初日　" + result.AvailableFrom) {
              LabeledContent(
                "初日より前に必要",
                value: yen(result.Current.BeforeAvailable) + " → "
                  + yen(result.Proposed.BeforeAvailable))
              LabeledContent(
                "初日以降に追加で必要",
                value: yen(result.Current.Total - result.Current.BeforeAvailable) + " → "
                  + yen(result.Proposed.Total - result.Proposed.BeforeAvailable))
              Text("初日より前の不足は副業の入金が間に合いません。前後の合計が全期間の必要手取りです。").font(.footnote)
            }
          }
          ForEach((result.Delays ?? []).indices, id: \.self) { i in
            if let delay = result.Delays?[i] { Text(delay.description) }
          }
          ForEach(result.Moves ?? [], id: \.BudgetID) { move in
            let category = cash.eligible.first { $0.ID == move.BudgetID }?.Category ?? "振替"
            Text(category + "　" + move.Payment + " に" + yen(move.Amount) + " ＋ 手数料" + yen(move.Fee))
          }
          if let relief = result.reliefSummary { Text(relief) }
          if let change = result.FirstIncrease { Text(change.summary("変更前")).bold() }
          comparison(result.Current, "現在の予算", !result.AvailableFrom.isEmpty)
          comparison(result.Proposed, "変更後", !result.AvailableFrom.isEmpty)
        } else {
          Section("予算込みの見通しで比較") {
            Text("入力した日以降に副業の入金を受け取れると仮定します。当日は支払いより先に着金する想定です。")
            if let available {
              DatePicker(
                "入金できる初日", selection: Binding(get: { available }, set: { self.available = $0 }),
                displayedComponents: .date)
              TextField("副業の手取り（円・任意）", text: $trial).keyboardType(.numberPad)
                .accessibilityIdentifier("trialNet")
              Text("入力すると、登録済みの入金に加えて、この日に一度だけ受け取ると仮定します。空欄なら日付だけで比較します。").font(.footnote)
              Button("日付を外す") {
                self.available = nil
                trial = ""
              }
            } else {
              Button("入金できる初日を指定") { available = TransferDraft.date(cash.start) }
            }
          }
          if let expenses = cash.AwaitingExpenses, !separateCards {
            Section("確認待ちの支出") {
              Toggle("確認待ちの支出を含める", isOn: $includeExpenses)
              DisclosureGroup(String(expenses.Items.count) + "件 ・ 計" + yen(expenses.Amount)) {
                ForEach(expenses.Items.indices, id: \.self) { i in
                  let item = expenses.Items[i]
                  LabeledContent(item.Date + " " + item.Category, value: yen(item.Amount))
                  if let card = item.Card { Text(card + " 別払い").font(.caption) }
                }
              }
              Text("日付と金額がそろった支出を試算に加えます。未確認の入金は含めません。").font(.footnote)
              if cash.CardRisk != nil {
                Text("カードの別払い分も含みます。カードだけを指定する場合はこの設定をオフにしてください。").font(.footnote)
              }
            }
          } else if cash.AwaitingUnavailable == true {
            Text("確認待ちの支出を加えられません。登録額を確認してください。")
          }
          if let risk = cash.CardRisk, !includeExpenses {
            PendingCardOptions(risk: risk, separateCards: $separateCards, scope: $scope)
            if separateCards && cash.AwaitingExpenses != nil {
              Text("単発の確認待ち支出も含める場合は、カードだけの別払いをオフにしてください。").font(.footnote)
            }
          }
          IncomeConditions(cash: cash, income: $income, excludeAll: $excludeAll)
          ForEach($drafts) { $draft in
            Section("残り予算からカード払いに変更") {
              Picker("予算", selection: $draft.budgetID) {
                ForEach(cash.eligible, id: \.ID) { b in
                  Text(b.Start + " " + b.Category + " ・ 残り" + yen(b.remaining)).tag(b.ID)
                }
              }
              if let b = cash.eligible.first(where: { $0.ID == draft.budgetID }) {
                Text(b.last(cash.start) + " より後、" + cash.end + " までの引落日を選びます。").font(.footnote)
              }
              TextField("振替額（円）", text: $draft.amount).keyboardType(.numberPad)
              LabeledContent("手数料（円）") {
                TextField("手数料", text: $draft.fee).keyboardType(.numberPad).multilineTextAlignment(
                  .trailing)
              }
              DatePicker("引落日", selection: $draft.payment, displayedComponents: .date)
              Button("この振替を外す") {
                let key = draft.id
                drafts.removeAll { $0.id == key }
              }
            }
          }
          if let option = cash.eligible.first(where: { b in !drafts.contains { $0.budgetID == b.ID }
          }) {
            Button("カード払いの仮定を追加") {
              if let last = TransferDraft.date(option.last(cash.start)),
                let payment = Calendar.current.date(byAdding: .day, value: 1, to: last)
              {
                drafts.append(TransferDraft(budgetID: option.ID, payment: payment))
              }
            }
          }
          Text("試算は保存されません。支払方法、引落日、予算、収入は変更しません。").font(.footnote)
        }
      }.safeAreaInset(edge: .bottom) {
        if result == nil {
          VStack {
            if !message.isEmpty { Text(message).font(.footnote).foregroundStyle(.red) }
            Button("追加手取りを試算") { Task { await compare() } }.buttonStyle(.borderedProminent)
          }.padding(10).frame(maxWidth: .infinity).background(.regularMaterial)
        }
      }
      .disabled(busy).scrollDismissesKeyboard(.interactively)
      .navigationTitle("副業と支払い").navigationBarTitleDisplayMode(.inline)
      .toolbar { Button("閉じる") { dismiss() } }
      .sheet(item: $trialDraft, onDismiss: {
        if saved { dismiss() }
      }) { draft in
        FactScreen(trialDraft: draft, onDraftSaved: { saved = true })
      }
    }
  }
  @ViewBuilder func comparison(_ plan: Cash.Plan, _ label: String, _ dated: Bool) -> some View {
    Section(label) {
      LabeledContent("必要な手取りの合計", value: yen(plan.Total))
      LabeledContent("最初の不足日", value: plan.Deadlines?.first?.Date ?? "なし")
      if dated { LabeledContent("初日より前に必要", value: yen(plan.BeforeAvailable)) }
      Text("同じ不足は重ねて計上しません。").font(.footnote)
      DisclosureGroup("期限と追加額") { Deadlines(plan: plan) }
      ForEach(plan.DebitRisks ?? [], id: \.Date) { d in
        Text(d.Date + " は出金が先だと" + yen(d.Additional) + "不足").font(.footnote)
      }
      FundingPeriods(plan: plan)
    }
  }
  func compare() async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    message = ""
    do {
      result = try await FundingPreview.preview(
        cash, available, drafts, income, excludeAll: excludeAll, separateCards: separateCards,
        scope: separateCards ? scope : nil, includeExpenses: includeExpenses,
        trial: trial)
    } catch {
      message = error.localizedDescription
    }
  }
}

private struct BalanceDates: View {
  let cash: Cash
  @State private var mode = 0
  var rows: [Cash.Month] {
    (mode == 0 ? cash.PeriodEnds : mode == 1 ? cash.MonthEnds : cash.BeforePaydays) ?? []
  }
  var body: some View {
    List {
      Picker("比較する日", selection: $mode) {
        Text("期末").tag(0)
        Text("月末").tag(1)
        Text("給与日前").tag(2)
      }.pickerStyle(.segmented)
      Section {
        Text("全期間の補填前の残高です。見込みの入金を含みます。")
        if mode == 2 {
          Text("給与とその前日が予測期間に入る場合に表示します。入金当日の不足額は、出金が先の場合です。")
        }
      }.font(.footnote)
      if rows.isEmpty { Text("対象の日がありません。") }
      ForEach(rows, id: \.Date) { row in
        Section {
          Text(row.Date).font(.headline)
          LabeledContent("必須支出のみ", value: yen(row.Required))
          LabeledContent("予算込み", value: yen(row.Planned)).foregroundStyle(
            row.Planned < 0 ? Color.red : Color.primary)
          if let day = row.Payday {
            Text("給与 " + day + (row.Confidence == "confirmed" ? "（確定）" : "（見込みを含む）"))
            if let n = row.RequiredRisk, n > 0 {
              Text("入金前の不足（必須支出のみ） " + yen(n)).foregroundStyle(.red)
            }
            if let n = row.PlannedRisk, n > 0 {
              Text("入金前の不足（予算込み） " + yen(n)).foregroundStyle(.red)
            }
          }
        }
      }
    }.navigationTitle("残高を比較").navigationBarTitleDisplayMode(.inline)
  }
}

private struct IncomeConditions: View {
  let cash: Cash
  @Binding var income: [IncomeDraft]
  @Binding var excludeAll: Bool
  @State private var expanded = false
  var body: some View {
    let options = (cash.EstimatedIncome ?? []).filter { x in !income.contains { $0.id == x.ID } }
    if !options.isEmpty || !income.isEmpty {
      Section("見込み入金の扱い") {
        Toggle("見込み入金をすべて除く", isOn: $excludeAll)
        if excludeAll {
          Text("全期間の見込み入金を除きます。個別の変更はオフにすると戻ります。").font(.footnote)
          DisclosureGroup("試算から外す入金（" + String(cash.EstimatedIncome?.count ?? 0) + "件）") {
            ForEach(cash.EstimatedIncome ?? [], id: \.ID) { item in
              Text(item.Date + " " + item.Category + " " + yen(item.Yen))
            }
          }
        } else {
          ForEach($income) { $draft in
            VStack(alignment: .leading) {
              Text(draft.income.Date + " " + draft.income.Category + " " + yen(draft.income.Yen))
              Toggle("期間内の入金なし", isOn: $draft.exclude).disabled(draft.income.Date == cash.end)
              if !draft.exclude {
                DatePicker("変更後の入金日", selection: $draft.date, displayedComponents: .date)
              }
              Button("この仮定を外す") {
                let key = draft.id
                income.removeAll { $0.id == key }
              }.buttonStyle(.borderless)
            }
          }
          if !options.isEmpty {
            DisclosureGroup("見込み入金を選ぶ", isExpanded: $expanded) {
              ForEach(options, id: \.ID) { item in
                Button(item.Date + " " + item.Category + " " + yen(item.Yen)) {
                  if let start = TransferDraft.date(item.Date),
                    let next = Calendar.current.date(byAdding: .day, value: 1, to: start)
                  {
                    expanded = false
                    income.append(
                      IncomeDraft(income: item, exclude: item.Date == cash.end, date: next))
                  }
                }.accessibilityIdentifier("estimate-" + item.ID)
              }
            }
          }
        }
      }
    }
  }
}

private struct FundingComparisonScreen: View {
  var risk: Cash.CardRiskInfo? = nil
  var expenses: Cash.ExpenseComparison? = nil
  var scenario: String { expenses != nil ? "支出を含めた場合" : risk == nil ? "除外後" : "別払い時" }
  let impact: Cash.IncomeImpact
  let planned: Bool
  var body: some View {
    List {
      Section(planned ? "予算込み ・ 全期間" : "必須支出のみ ・ 全期間") {
        if let risk {
          Text("請求に含まれるか未確認の残額を、それぞれの引落予定日に別途支払う試算です。見込み入金を含みます。登録内容は変わりません。")
          LabeledContent("別払いの合計", value: yen(risk.Amount))
        } else if let expenses {
          Text("日付と金額がそろった確認待ちの支出をすべて支払う試算です。見込み入金は含め、未確認の入金は除きます。登録内容は変わりません。")
          LabeledContent("確認待ちの支出合計", value: yen(expenses.Amount))
          if expenses.Items.contains(where: { $0.Card != nil }) {
            Text("カードの別払い分も含みます。別払いだけの試算とは合算しません。")
          }
        } else {
          Text("見込み入金がすべて期間内に入らない場合の試算です。登録済みの入出金は変わりません。")
        }
        if risk != nil || expenses != nil {
          LabeledContent(
            "最初の不足日",
            value: (impact.CurrentFirst.isEmpty ? "なし" : impact.CurrentFirst) + " → "
              + (impact.First.isEmpty ? "なし" : impact.First))
        }
        LabeledContent("通常の必要手取り", value: yen(impact.CurrentTotal))
        LabeledContent(scenario + "の必要手取り", value: yen(impact.Total))
          .accessibilityIdentifier(expenses != nil ? "expenseTotal" : risk == nil ? "incomeTotal" : "cardTotal")
        LabeledContent("全期間の差額", value: yen(impact.Total - impact.CurrentTotal))
      }
      Section("必要手取りが初めて増える日") {
        if let d = impact.FirstExtra {
          Text(d.Date + " までにさらに" + d.difference + "必要")
          LabeledContent("その日までの累計", value: yen(d.Current) + " → " + yen(d.Without))
        } else {
          Text("日末の不足を補う金額は増えません。")
        }
      }
      if let d = impact.FirstDebit {
        Section("出金が先の場合に不足が初めて増える日") {
          LabeledContent(d.Date, value: yen(d.Current) + " → " + yen(d.Without))
          Text("補填前の不足額です。手取りに足しません。")
        }
      }
      if let risk {
        Section("別払いと仮定した利用分") {
          ForEach(risk.Charges.indices, id: \.self) { i in
            let c = risk.Charges[i]
            VStack(alignment: .leading) {
              LabeledContent(c.Card + " ・ " + c.Category, value: yen(c.Amount))
              Text(c.Use + " 利用 → " + c.Payment + " 引落予定").font(.caption)
            }.accessibilityElement(children: .ignore)
              .accessibilityLabel(
                Text(
                  verbatim: c.Card + " " + c.Category + " " + yen(c.Amount) + " " + c.Use + " 利用 "
                    + c.Payment + " 引落予定")
              )
              .accessibilityIdentifier("pendingCharge-" + String(i))
          }
        }
      }
      if let expenses {
        Section("仮に含めた支出") {
          ForEach(expenses.Items.indices, id: \.self) { i in
            let item = expenses.Items[i]
            VStack(alignment: .leading) {
              LabeledContent(item.Category, value: yen(item.Amount))
              Text(item.Date + (item.Card.map { " ・ " + $0 + " 別払い" } ?? "")).font(.caption)
            }
          }
        }
      }
      Section(scenario + "の補填期限") {
        if impact.Total == 0 { Text("追加の入金は不要です。") }
        ForEach(impact.Periods.filter { $0.Additional > 0 }, id: \.Start) { p in
          DisclosureGroup {
            ForEach((impact.Deadlines ?? []).filter { p.contains($0.Date) }, id: \.Date) { d in
              VStack(alignment: .leading) {
                LabeledContent(d.Date + " まで", value: yen(d.Additional))
                Text("累計 " + yen(d.Cumulative)).font(.caption)
              }
            }
          } label: {
            VStack(alignment: .leading) {
              Text(p.label)
              Text("追加手取り " + yen(p.Additional)).font(.caption)
            }
          }
        }
      }
    }.navigationTitle(expenses != nil ? "確認待ちの支出を含めた場合" : risk == nil ? "見込み入金を除いた場合" : "未確認分を別払いにした場合").navigationBarTitleDisplayMode(
      .inline)
  }
}

private struct PeriodBalanceRows: View {
  let balance: Cash.PeriodBalance
  let planned: Bool
  private func row(_ title: String, _ value: String) -> some View {
    let amount = Cash.PeriodBalance.amount(value)
    return LabeledContent(title, value: amount).monospacedDigit()
      .accessibilityElement(children: .ignore)
      .accessibilityLabel(Text(title + "、" + amount))
  }
  var body: some View {
    VStack(spacing: 6) {
      row("期首残高", planned ? balance.PlannedOpening : balance.RequiredOpening)
      row("入金合計", balance.Income)
      if balance.EstimatedIncome != "0" {
        row("うち見込み入金", balance.EstimatedIncome).font(.caption)
      }
      row("出金合計", balance.Expense)
      if balance.EstimatedExpense != "0" {
        row("うち見込み出金", balance.EstimatedExpense).font(.caption)
      }
      if planned { row("生活費などの予算", balance.Allocation) }
      Divider()
      row("補填前の期末残高", planned ? balance.PlannedClosing : balance.RequiredClosing).bold()
    }.padding(.vertical, 6)
  }
}

private struct PeriodSources: View {
  let sources: [Cash.PeriodSource]
  let cash: Cash
  let planned: Bool
  let editPending: (String) -> Void
  let refresh: () -> Void

  var body: some View {
    let days = planned ? cash.Planned.Days : cash.Required.Days
    List {
      Text("合計に反映した分です。費目を開いて日付を選ぶと、その日の残高とすべての入出金を確認できます。")
        .font(.footnote)
      ForEach(sources.indices, id: \.self) { i in
        let source = sources[i]
        DisclosureGroup {
          ForEach(source.Lines.indices, id: \.self) { j in
            let line = source.Lines[j]
            if let day = days.first(where: { $0.Date == line.Date }) {
              NavigationLink {
                CashBreakdown(editPending: editPending, cash: cash, day: day,
                              planned: planned, refresh: refresh)
              } label: {
                VStack(alignment: .leading) {
                  Text(line.Date)
                  LabeledContent(line.label, value: Cash.PeriodBalance.amount(line.Yen))
                    .font(.subheadline).monospacedDigit()
                }
              }.accessibilityLabel(Text(line.Date + "、" + line.label + "、" + Cash.PeriodBalance.amount(line.Yen)))
            }
          }
        } label: {
          VStack(alignment: .leading) {
            Text(source.title)
            Text(Cash.PeriodBalance.amount(source.Total)).bold().monospacedDigit()
          }.accessibilityElement(children: .combine)
            .accessibilityLabel(Text(source.title + "、" + Cash.PeriodBalance.amount(source.Total)))
        }
      }
    }.navigationTitle("費目別の内訳")
  }
}
