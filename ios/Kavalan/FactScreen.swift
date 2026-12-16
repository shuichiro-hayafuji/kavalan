import SwiftUI

struct FactScreen: View {
  var startPending = false
  var pendingTarget: FactInput.PendingTarget?
  var trialDraft: BudgetChat.TrialDraft?
  var onDraftSaved: (() -> Void)?
  var onReask: (() -> Void)?
  @Environment(\.dismiss) private var dismiss
  @State private var basis: FactInput.Basis?
  @State private var editingPending = false
  @State private var billing = false
  @State private var recurring = false
  @State private var correction: FactInput.PayCorrection?
  @State private var correctionLine = 0
  @State private var showMatches = false
  @State private var showCSV = false
  @State private var balanceMode = false
  @State private var sixPeriods = true
  @State private var date = Date()
  @State private var balanceNote = ""
  @State private var suggestion: FactInput.Balance?
  private var hasNote: Bool { !balanceNote.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
  @State private var balance = ""
  @State private var source = ""
  @State private var status = [String: String]()
  @State private var text = ""
  @State private var supportsAI = false
  @State private var code = ""
  @State private var grant: BudgetChat.Grant?
  @State private var batch: FactInput.Batch?
  @State private var choices = [Int: Int]()
  @State private var drafts = [FactInput.Draft]()
  @State private var pairs = [FactInput.Pair]()
  @State private var matches = [Int: String]()
  @State private var review: FactInput.Review?
  @State private var pending: FactInput.Token?
  @State private var saved: FactInput.Result?
  @State private var busy = false
  @State private var warning = ""
  @State private var stale = false
  private var expense: Bool { (trialDraft?.Row.Candidate.Fact.Yen ?? 0) < 0 }
  var day: String { String(FactInput.format(date).prefix(10)) }
  private var missingStatus: Bool {
    basis?.on(day).contains { item in
      !["included", "pending"].contains(status[item.ID] ?? "")
    } ?? false
  }
  private enum Stage: Hashable { case input, choices, edit, match, review, saved }
  private var stage: Stage {
    if saved != nil { return .saved }
    if review != nil { return .review }
    if !pairs.isEmpty { return .match }
    if !drafts.isEmpty { return .edit }
    return batch == nil ? .input : .choices
  }
  var body: some View {
    NavigationStack {
      VStack(spacing: 0) {
        Form {
          if let saved {
            Section("反映しました") {
              Text(balanceMode ? "基準残高を更新しました。" : String(saved.Count) + "件の入出金予定を更新しました。")
              BudgetGapNotice(gaps: saved.BudgetGaps)
              SavedForecast(current: saved.Current)
              if trialDraft == nil && pendingTarget == nil { Button("続けて入力") { Task { await load(clear: true) } } }
            }
          } else if let review {
            Impact(
              review: review, balanceMode: balanceMode, date: day)
          } else if let basis {
            if drafts.isEmpty && batch == nil && pairs.isEmpty {
              Picker("入力内容", selection: $balanceMode) {
                Text("入出金予定").tag(false)
                Text("基準残高").tag(true)
              }.pickerStyle(.segmented).onChange(of: balanceMode) { _, _ in warning = "" }
              Text((API.ownerBuild ? "本人用の記録 ・ " : "架空データ専用 ・ ") + basis.Start + " 〜 " + basis.End).font(.footnote)
            }
            if !pairs.isEmpty {
              if balanceMode {
                Text("追加期間の予定と明細を照合します。まだ残高は更新されていません。")
              }
              Button(balanceMode ? "残高の入力に戻る" : "候補に戻る") {
                pairs = []
                matches = [:]
              }
              PaymentMatching(pairs: pairs, choices: $matches)
            } else if balanceMode {
              balanceEditor(basis)
            } else if !drafts.isEmpty {
              Section("選んだ行だけを反映します") {
                Text("基準日時　" + basis.Balance.AsOf).font(.footnote)
                if let pendingTarget {
                  Text(pendingTarget.origin + "で選んだ予定です。内容を確認して反映対象に選んでください。")
                } else if let draft = trialDraft, let before = draft.Row.Before {
                  Text("入金日の訂正案です。ほかの試算条件は反映しません。")
                  Text(before.Category + "　" + before.Date + " → " + draft.Row.Candidate.Fact.Date)
                } else if expense {
                  Text("選んだ支出案です。支払日、金額、費目、確度と根拠を確認してください。ほかの案や予算は反映しません。")
                } else if trialDraft != nil {
                  Text("試算で仮置きした入金です。入金日、手取り、確度と根拠を確認してください。予算や他の予定は変わりません。")
                } else {
                  Button(editingPending ? "入力に戻る" : "説明に戻る") {
                    editingPending = false
                    drafts = []
                    warning = ""
                  }
                }
              }
              ForEach($drafts) { $draft in
                FactEditor(draft: $draft, start: basis.Start, end: basis.End, expense: expense)
              }
            } else if let batch {
              pick(batch)
            } else {
              input
            }
          }
        }
        .id(stage)
        .disabled(busy || pending != nil || stale).scrollDismissesKeyboard(.interactively)
        VStack(spacing: 8) {
          if busy { ProgressView() }
          if !warning.isEmpty { Text(warning).font(.footnote).foregroundStyle(.red) }
          if !busy && saved == nil {
            if stale || basis == nil {
              if let pendingTarget {
                if stale && pendingTarget.fromChat, let onReask {
                  Button("最新の家計で相談する") {
                    onReask()
                    dismiss()
                  }
                } else {
                  Button(pendingTarget.origin + "に戻る") { dismiss() }
                }
              } else if trialDraft != nil && stale {
                Button("相談に戻る") { dismiss() }
              } else {
                Button("最新の記録を取得") { Task { await load(clear: false) } }
              }
            } else if let review {
              if pending == nil {
                Button("訂正する") { Task { await discard(review, close: false) } }
              }
              Button(pending == nil ? "家計に反映" : "反映結果を確認") { Task { await confirm(review) } }
                .buttonStyle(.borderedProminent)
            } else if balanceMode || !drafts.isEmpty {
              Button("反映前の残高を確認") { Task { await preview() } }.buttonStyle(.borderedProminent)
                .disabled(
                  (balanceMode && (hasNote || missingStatus)) || matches.count != pairs.count
                    || (!balanceMode && !drafts.contains { $0.value.Select }))
            } else if let batch {
              Button("候補を編集") { open(batch) }.buttonStyle(.borderedProminent).disabled(
                !choices.values.contains { $0 >= 0 } || batch.Groups.contains {
                  $0.needsChoice && (choices[$0.Line] ?? -2) == -2
                })
            } else {
              Button("候補を作る") { Task { await extract() } }.buttonStyle(.borderedProminent)
                .disabled(text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
          }
        }.frame(maxWidth: .infinity).padding(12).background(.regularMaterial)
      }
      .navigationTitle(review == nil ? "入出金を入力" : "反映前の確認").navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button(saved != nil ? "完了" : review == nil ? "閉じる" : "破棄") {
            if let review { Task { await discard(review, close: true) } } else { dismiss() }
          }.disabled(busy || pending != nil)
        }
      }
      .interactiveDismissDisabled(busy || pending != nil || review != nil)
      .sheet(item: $correction, onDismiss: { Task { await load(clear: false) } }) { item in
        if let basis {
          BillingScreen(basis: basis, recurring: true, correctionKey: item.Key, payCorrection: item,
            onPaySaved: {
              var lines = FactInput.sourceLines(text)
              if lines.indices.contains(correctionLine - 1) {
                lines.remove(at: correctionLine - 1)
                text = lines.joined(separator: "\n")
              }
            })
        }
      }
      .sheet(isPresented: $recurring, onDismiss: { Task { await load(clear: false) } }) {
        if let basis { BillingScreen(basis: basis, recurring: true, inputGrant: grant) }
      }
      .sheet(isPresented: $billing, onDismiss: { Task { await load(clear: false) } }) {
        if let basis { BillingScreen(basis: basis) }
      }
      .sheet(isPresented: $showMatches, onDismiss: { Task { await load(clear: false) } }) {
        MatchHistory()
      }
      .sheet(isPresented: $showCSV, onDismiss: { Task { await load(clear: false) } }) {
        if let basis { StatementScreen(basis: basis) }
      }
      .task {
        if basis == nil {
          await load(clear: false)
          if startPending && basis != nil && !Task.isCancelled { await openPending() }
        }
        #if targetEnvironment(simulator)
          if !API.ownerSession { supportsAI = (try? await BudgetChat.usesPlan()) == true }
        #endif
      }
    }
  }
  @ViewBuilder private var input: some View {
    Section {
      Button("明細CSVを取り込む") { showCSV = true }
      HStack {
        Button("照合結果を見直す") { showMatches = true }.frame(maxWidth: .infinity)
        Divider()
        Button("未確認の予定を更新") { Task { await openPending() } }.frame(maxWidth: .infinity)
      }.buttonStyle(.borderless).fixedSize(horizontal: false, vertical: true)
      HStack {
        Button("カード請求を更新") { billing = true }.frame(maxWidth: .infinity)
        Divider()
        Button("継続予定を管理") { recurring = true }.frame(maxWidth: .infinity)
      }.buttonStyle(.borderless).fixedSize(horizontal: false, vertical: true)
    }
    Section("1行に1件、最大10件") {
      TextField("日付、費目、金額、入金か支払いかを入力", text: $text, axis: .vertical).lineLimit(3...10)
        .accessibilityIdentifier("explanation")
      Text("空行は読み飛ばします。年は予測期間内で一つに決まる場合だけ補います。「候補を作る」は外部AIに送信しません。給与や賞与は手取り額を入力してください。額面からの換算は行いません。").font(.footnote)
    }
    aiSupport(nil)
    #if DEBUG && targetEnvironment(simulator)
      Section("例を入力欄に入れる") {
        ForEach(
          [
            "3月27日の固定費を翌月10日に変更", "4月3日に交通費を2400円支払い", "副業で8000円入金", "固定費を4月2日に変更", "固定費を翌月10日に変更",
            "4月15日の給与は4月16日に82000円入金で確定", "4月5日に追加収入で7000円入金",
            "4月15日の給与は額面10万円、手取り82000円",
            "4月3日にStudio 365を900円支払い",
          ], id: \.self
        ) { example in
          Button(example) { text += (text.isEmpty ? "" : "\n") + example }
        }
      }
    #endif
  }
  @ViewBuilder private func pick(_ b: FactInput.Batch) -> some View {
    Button("説明を修正") {
      batch = nil
      warning = ""
    }
    ForEach(b.Groups, id: \.Line) { g in
      Section(String(g.Line) + "行目") {
        let lines = FactInput.sourceLines(text)
        if lines.indices.contains(g.Line - 1) { Text(lines[g.Line - 1]) }
        if let options = g.Choices, !options.isEmpty {
          if let pay = g.Recurring, !pay.isEmpty {
            Text("同じ日の継続入金があります。訂正するときはこの回だけを開いてください。ほかの行は反映されません。")
            ForEach(pay) { item in
              Text("対象日 " + item.Use + " ・ 入金日 " + item.Payment)
              if item.Amount == item.Before {
                Text("同額の見込みがあります　" + yen(item.Before))
              } else {
                Button("この回だけ訂正　" + yen(item.Before) + " → " + yen(item.Amount)) {
                  correctionLine = g.Line
                  correction = item
                }.buttonStyle(.borderless)
              }
            }
          } else if options.count > 1 && options.contains(where: { $0.Before == nil }) {
            Text("同じ費目の予定があります。更新しますか、別の予定として追加しますか？")
          }
          Picker(
            "登録方法",
            selection: Binding(get: { choices[g.Line] ?? -2 }, set: { choices[g.Line] = $0 })
          ) {
            if g.needsChoice { Text("選択してください").tag(-2) }
            Text("今回は除外").tag(-1)
            ForEach(options.indices, id: \.self) { i in
              Text(g.needsChoice ? options[i].choiceLabel : options[i].Candidate.Fact.label).tag(i)
            }
          }.pickerStyle(.inline)
        } else {
          Text(g.Problem + " この行は含めません。").foregroundStyle(.secondary)
        }
      }
    }
  }
  @ViewBuilder private func aiSupport(_ balanceBasis: FactInput.Basis?) -> some View {
    if supportsAI {
      Section("ChatGPTで入力を支援") {
        Text("送信を選ぶと、この欄の説明文だけをOpenAIに渡します。ChatGPTの契約枠を使います。口座番号や氏名を含めず、架空データでお試しください。").font(
          .footnote)
        if let grant {
          if let balanceBasis {
            Button("説明文をAIに送信して残高の候補を作る") {
              Task { await suggestBalance(balanceBasis, grant: grant) }
            }.disabled(!hasNote)
          } else {
            Button("説明文をAIに送信して候補を作る") { Task { await extract(grant: grant) } }
              .disabled(text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            Text("「継続予定を管理」でも説明文を送信できます。").font(.footnote)
          }
          Button("コードを入れ直す") {
            self.grant = nil
            warning = ""
          }
        } else {
          Text("同じMacのブラウザで「iPhoneシミュレータと接続」を開き、入力支援用のコードを発行してください。接続は15分間有効です。").font(.footnote)
          SecureField("8桁の入力支援用コード", text: $code).keyboardType(.numberPad)
          Button("入力支援に接続") { Task { await connect() } }.disabled(code.count != 8)
        }
      }
    }
  }
  @ViewBuilder private func balanceEditor(_ b: FactInput.Basis) -> some View {
    Section("現在の基準") {
      Text(b.Balance.AsOf + "　" + yen(b.Balance.Yen))
      Text(b.Balance.Source)
    }
    Section("説明から残高を読み取る") {
      TextField("例　3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ", text: $balanceNote, axis: .vertical)
        .lineLimit(2...5).onChange(of: balanceNote) { _, _ in
          suggestion = nil
          warning = ""
        }
      Text("日本時間で残高1件と取得元を入力してください。「残高の候補を作る」は外部AIに送信しません。").font(.footnote)
      #if DEBUG && targetEnvironment(simulator)
        if !hasNote {
          Button("架空の残高例を入力") {
            balanceNote = "3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ"
          }
        }
      #endif
      Button("残高の候補を作る") { Task { await suggestBalance(b) } }.disabled(!hasNote)
      if let suggestion {
        Text(
          ["未反映", suggestion.AsOf, yen(suggestion.Yen), suggestion.Source].joined(separator: " ・ "))
        Button("候補を入力欄に移す") {
          guard let stamp = ISO8601DateFormatter().date(from: suggestion.AsOf) else {
            warning = "日時を確認してください。"
            return
          }
          date = stamp
          balance = String(suggestion.Yen)
          source = suggestion.Source
          status = [:]
          self.suggestion = nil
          balanceNote = ""
        }
      }
      if hasNote {
        Button("説明を破棄して手入力") {
          balanceNote = ""
          suggestion = nil
        }
      }
    }
    aiSupport(b)
    Section("新しい基準") {
      DatePicker("基準日時（日本時間）", selection: $date, displayedComponents: [.date, .hourAndMinute])
        .environment(\.timeZone, FactInput.jst)
        .onChange(of: date) { _, _ in status = [:] }
      TextField("残高（円）", text: $balance).keyboardType(.numbersAndPunctuation)
        .accessibilityIdentifier("balanceAmount")
      TextField("根拠・取得元", text: $source)
      Text("基準日を進めると以前の日付には戻せません。残高がマイナスなら先頭に - を付けます。").font(.footnote)
    }
    if missingStatus {
      Text("当日の確定明細が残高に含まれるか選んでください。").font(.footnote)
    }
    ForEach(b.on(day), id: \.ID) { item in
      Section(item.Category + "　" + (item.Yen.map(yen) ?? "未確認")) {
        Picker(
          "基準残高に含まれますか？",
          selection: Binding(get: { status[item.ID] ?? "" }, set: { status[item.ID] = $0 })
        ) {
          Text("未選択").tag("")
          Text("反映済み").tag("included")
          Text("これから").tag("pending")
        }.pickerStyle(.segmented)
      }
    }
    Section("予測期間") {
      Toggle("当期を含む6期間分まで見通しを延ばす", isOn: $sixPeriods)
    }
  }
  private func suggestBalance(_ b: FactInput.Basis, grant: BudgetChat.Grant? = nil) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    warning = ""
    suggestion = nil
    do {
      suggestion = try await FactInput.balanceCandidate(
        balanceNote, version: b.Version, grant: grant)
    } catch let e as API.Issue {
      warning = e.localizedDescription
      stale = e.conflict
    } catch { warning = error.localizedDescription }
  }
  private func load(clear: Bool) async {
    busy = true
    defer { busy = false }
    warning = ""
    stale = false
    if clear {
      text = ""
      balanceNote = ""
    }
    suggestion = nil
    editingPending = false
    basis = nil
    batch = nil
    drafts = []
    pairs = []
    matches = [:]
    choices = [:]
    status = [:]
    review = nil
    saved = nil
    pending = nil
    balance = ""
    source = ""
    do {
      let b: FactInput.Basis = try await API.request("basis")
      guard let stamp = ISO8601DateFormatter().date(from: b.Balance.AsOf) else {
        throw API.Issue("基準日時を確認してください。")
      }
      if let pendingTarget {
        guard pendingTarget.version == b.Version else {
          throw pendingTarget.conflict
        }
        let list: FactInput.PendingFacts = try await API.request("facts/pending")
        drafts = [FactInput.Draft(try list.selected(pendingTarget))]
        editingPending = true
      } else if let trialDraft {
        guard trialDraft.Version == b.Version else {
          stale = true
          warning = "家計が更新されました。最新の家計で再試算してください。"
          return
        }
        drafts = [FactInput.Draft(trialDraft.Row)]
      }
      date = stamp
      basis = b
    } catch {
      stale = (error as? API.Issue)?.conflict == true
      warning = error.localizedDescription
    }
  }
  private func openPending() async {
    guard !busy else { return }
    busy = true
    warning = ""
    defer { busy = false }
    do {
      let list: FactInput.PendingFacts = try await API.request("facts/pending")
      guard list.Version == basis?.Version else {
        stale = true
        warning = "家計が更新されました。最新の記録を取得してください。"
        return
      }
      guard !list.Rows.isEmpty else {
        warning = "直接更新できる未確認の予定はありません。"
        return
      }
      editingPending = true
      drafts = list.Rows.map { FactInput.Draft($0) }
    } catch { warning = error.localizedDescription }
  }
  private func connect() async {
    guard !busy else { return }
    busy = true
    warning = ""
    defer {
      busy = false
      code = ""
    }
    do {
      grant = try await BudgetChat.connect(code, forFacts: true)
    } catch { warning = error.localizedDescription }
  }
  private func extract(grant: BudgetChat.Grant? = nil) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    warning = ""
    choices = [:]
    do {
      let b = try await FactInput.extract(text, grant: grant)
      guard b.Version == basis?.Version else {
        stale = true
        throw API.Issue("記録が更新されました。再取得してください。")
      }
      for g in b.Groups where !g.needsChoice && g.Choices?.count == 1 { choices[g.Line] = 0 }
      if choices.count == b.Groups.count { open(b) } else { batch = b }
    } catch { warning = error.localizedDescription }
  }
  private func open(_ b: FactInput.Batch) {
    let lines = FactInput.sourceLines(text)
    let rows = b.Groups.compactMap { g -> FactInput.Draft? in
      guard let i = choices[g.Line], let options = g.Choices, options.indices.contains(i) else {
        return nil
      }
      var draft = FactInput.Draft(options[i])
      if lines.count > 1, lines.indices.contains(g.Line - 1) {
        draft.sourceLine = String(g.Line) + "行目　「" + lines[g.Line - 1] + "」"
      }
      return draft
    }
    guard !rows.isEmpty else {
      warning = "変更する予定を選んでください。"
      return
    }
    warning = ""
    batch = nil
    drafts = rows
  }
  private func preview() async {
    guard let basis, !busy else { return }
    busy = true
    defer { busy = false }
    warning = ""
    do {
      let r: FactInput.Review
      let decisions = pairs.indices.compactMap { i in matches[i].map { pairs[i].decision($0) } }
      if balanceMode {
        r = try await FactInput.rebase(
          basis, date, balance, source, status, sixPeriods: sixPeriods, decisions: decisions)
      } else {
        r = try await FactInput.review(basis.Version, drafts, decisions: decisions)
      }
      if let unresolved = r.Pairs, !unresolved.isEmpty {
        pairs = unresolved
        matches = [:]
        return
      }
      if r.ID.isEmpty {
        let blocked = (r.Rows ?? []).filter { $0.Status == "review" }
        for i in drafts.indices where drafts[i].value.Select {
          let id = drafts[i].value.Fact.ID
          if let row = blocked.first(where: { $0.Candidate.Fact.ID == id }) {
            drafts[i].duplicate = !(row.Matches ?? []).isEmpty
            drafts[i].recurring = row.RecurringIncome ?? []
            drafts[i].otherMatches = (row.Matches?.count ?? 0) > (row.RecurringIncome?.count ?? 0)
            drafts[i].value.IncomeToken = row.Candidate.IncomeToken
            drafts[i].value.Distinct = row.Candidate.Distinct
          }
        }
        warning = blocked.isEmpty ? "反映する変更はありません。" : "重複の可能性があります。該当する行を外すか、別の取引か確認してください。"
        return
      }
      review = r
    } catch {
      warning = error.localizedDescription
      stale = (error as? API.Issue)?.conflict == true
    }
  }
  private func discard(_ r: FactInput.Review, close: Bool) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    do {
      try await FactInput.discard(r)
      review = nil
      pairs = []
      matches = [:]
      warning = ""
      if close { dismiss() }
    } catch { warning = "候補を破棄できませんでした。もう一度お試しください。" }
  }
  private func confirm(_ r: FactInput.Review) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    warning = ""
    let token =
      pending ?? FactInput.Token(ID: r.ID, Version: r.Version, OperationID: UUID().uuidString)
    pending = token
    do {
      saved = try await FactInput.confirm(token)
      onDraftSaved?()
      pending = nil
      review = nil
    } catch let e as API.Issue {
      pending = nil
      warning = e.localizedDescription
      stale = e.conflict
    } catch { warning = "通信が途切れました。同じ操作で結果を確認してください。" }
  }
}

private struct FactEditor: View {
  @Binding var draft: FactInput.Draft
  let start, end: String
  let expense: Bool
  var body: some View {
    Section(draft.before == nil ? "追加" : "変更") {
      if let source = draft.sourceLine { Text(source).font(.footnote) }
      if expense && draft.duplicate {
        Text("同日同額の出金があります。別の取引か確認してください。")
      } else if draft.income && draft.duplicate && draft.otherMatches {
        Text("同日同額の入金があります。別の入金か確認してください。")
      }
      if let before = draft.before { Text("変更前　" + before.label).font(.footnote) }
      Button {
        draft.value.Select.toggle()
      } label: {
        Label(
          draft.value.Select ? "反映対象から外す" : "反映対象に選ぶ",
          systemImage: draft.value.Select ? "checkmark.circle.fill" : "circle"
        )
        .frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
      }.accessibilityValue(draft.value.Select ? "選択済み" : "未選択").accessibilityIdentifier(
        "includeFact")
      TextField("費目", text: $draft.value.Fact.Category)
      Picker("入出金", selection: $draft.income) {
        Text("入金").tag(true)
        Text("出金").tag(false)
      }.pickerStyle(.segmented).disabled(expense)
      TextField("金額（円・空欄は未確認）", text: $draft.amount).keyboardType(.numberPad)
        .accessibilityIdentifier("factAmount")
      if let d = TransferDraft.date(draft.value.Fact.Date) {
        DatePicker(
          "日付", selection: Binding(get: { d }, set: { draft.value.Fact.Date = stamp($0) }),
          displayedComponents: .date)
        Button("日付を未確認に戻す") {
          draft.value.Fact.Date = ""
          draft.value.Fact.Confidence = "unknown"
        }
      } else {
        Button("日付を指定（現在は未確認）") { draft.value.Fact.Date = start }
      }
      Picker("確度", selection: $draft.value.Fact.Confidence) {
        Text("確定").tag("confirmed")
        Text("見込み").tag("estimated")
        Text("未確認").tag("unknown")
      }.pickerStyle(.segmented)
      LabeledContent("根拠") { TextField("取得元", text: $draft.value.Evidence.Source) }
      if draft.value.Fact.Confidence == "unknown" {
        Text("未確認のため残高には含めません。").font(.footnote)
      } else if draft.value.Fact.Date < start || draft.value.Fact.Date > end {
        Text("計算期間外の予定です。").font(.footnote)
      }
      if draft.value.Fact.Date == start && draft.value.Fact.Confidence == "confirmed" {
        Toggle("基準残高に反映済み", isOn: $draft.value.Evidence.Included)
      }
      ForEach(draft.recurring.indices, id: \.self) { i in
        let entry = draft.recurring[i]
        Text("同日の継続入金　" + yen(entry.Yen))
        if entry.Included { Text("残高反映済み") }
        if entry.Linked { Text("銀行照合済み") }
        Text("入力額 − 継続額　" + (entry.Delta > 0 ? "+" : "") + yen(entry.Delta))
      }
      if !draft.recurring.isEmpty {
        Text("同じ入金ならこの行を外してください。継続額の訂正は継続予定から行えます。").font(.footnote)
        if draft.otherMatches { Text("ほかにも同日同額の記録があります。") }
      }
      if draft.duplicate {
        Toggle("別の取引と確認しました", isOn: $draft.value.Distinct)
          .accessibilityIdentifier("distinctFact")
      }
    }
    .onChange(of: draft.value.Fact.Date) { _, _ in reset() }
    .onChange(of: draft.income) { _, _ in reset() }
    .onChange(of: draft.amount) { _, _ in reset() }
    .onChange(of: draft.value.Fact.Confidence) { _, _ in reset() }
    .onChange(of: draft.value.Fact.Category) { _, _ in clearChoice() }
    .onChange(of: draft.value.Evidence.Included) { _, _ in clearChoice() }
  }
  func clearChoice() {
    draft.value.Distinct = false
    draft.value.IncomeToken = nil
    draft.recurring = []
    draft.duplicate = false
  }
  func reset() {
    clearChoice()
    draft.value.Evidence.Included = false
  }
}

struct BudgetGapNotice: View {
  let gaps: [Cash.BudgetGap]?
  var body: some View {
    if let gaps, !gaps.isEmpty {
      Text("予算が未設定の期間があります").bold()
      Text("この期間の未設定分は、予算込みの残高からも引いていません。").font(.footnote)
      ForEach(gaps, id: \.self) { gap in
        Text((gap.Category.isEmpty ? "全費目" : gap.Category) + "　" + gap.Start + " 〜 " + gap.End)
          .font(.footnote)
      }
    }
  }
}

struct Impact: View {
  let review: FactInput.Review
  let balanceMode: Bool
  let date: String
  var body: some View {
    if balanceMode {
      Section("基準残高を更新") {
        Text(review.BeforeBalance.AsOf + "　" + yen(review.BeforeBalance.Yen))
        if let after = review.AfterBalance {
          Text("変更後　" + after.AsOf + "　" + yen(after.Yen) + " ・ " + after.Source)
        }
        Text("基準日を進めると以前の日付には戻せません。").font(.footnote)
      }
      MatchedPayments(pairs: (review.MatchedIncome ?? []) + (review.MatchedDebits ?? []))
      if let extra = review.Extension {
        Section("見通しに追加する期間") {
          Text(extra.Start + " 〜 " + extra.End)
          Text("登録済みの入出金と継続予定を使います。単発の入金や予算は繰り返しません。").font(.footnote)
          BudgetGapNotice(gaps: extra.BudgetGaps)
          DisclosureGroup("追加期間の明細（" + String(extra.Items?.count ?? 0) + "件）") {
            ForEach(extra.Items ?? [], id: \.ID) { item in
              Text(item.Date + "　" + item.Category + "　" + (item.Yen.map(yen) ?? "金額未確認"))
              Text(item.balanceStatus).font(.footnote)
            }
          }
        }
      }
      if let past = review.PastConfirmed, !past.isEmpty {
        Section("新しい基準日より前の確定明細") {
          Text("更新後の計算から外れます。まだ入出金がなければ、更新を破棄して予定日を訂正してください。")
            .font(.footnote)
          DisclosureGroup("確定明細を確認（" + String(past.count) + "件）") {
            ForEach(past, id: \.ID) { item in
              Text(item.Date + "　" + item.Category + "　" + (item.Yen.map(yen) ?? "金額未確認"))
              if !item.Evidence.Source.isEmpty {
                Text("根拠　" + item.Evidence.Source).font(.footnote)
              }
            }
          }
        }
      }
      if let past = review.PastPending, !past.isEmpty {
        Section("新しい基準日より前の未確定分 ・ 計算対象外") {
          ForEach(past, id: \.ID) { item in
            Text(item.Date + "　" + item.Category + "　" + (item.Yen.map(yen) ?? "金額未確認"))
          }
        }
      }
      ForEach(review.Items ?? [], id: \.ID) { item in
        VStack(alignment: .leading) {
          Text(item.Category + "　" + (item.Yen.map(yen) ?? "金額未確認"))
          Text(item.balanceStatus).font(.footnote)
        }
        .accessibilityElement(children: .contain)
      }
    } else {
      MatchedPayments(pairs: (review.MatchedIncome ?? []) + (review.MatchedDebits ?? []))
      ForEach(review.Rows ?? [], id: \.Candidate.Fact.ID) { row in
        Section(row.Status == "registered" ? "登録済み" : row.Before == nil ? "追加" : "変更") {
          if let before = row.Before { Text("変更前　" + before.label) }
          Text(row.Candidate.Fact.label)
          if !(row.RecurringIncome ?? []).isEmpty { Text("同日の継続入金とは別に計上します。") }
          if let delta = row.AmountDelta {
            Text("登録額の差 " + (delta > 0 ? "+" : "") + yen(delta))
          }
          if let amount = row.NewlyCounted {
            Text("残高に新たに含める額 " + (amount > 0 ? "+" : "") + yen(amount)).bold()
          }
          if let impact = row.RemovalImpact {
            Text("この予定を外した場合の残高の増減 " + (impact > 0 ? "+" : "") + yen(impact)).bold()
          }
          Text("根拠　" + row.Candidate.Evidence.Source).font(.footnote)
          if let reason = row.RemovalReason {
            Text("計算対象外 ・ " + reason)
          } else if row.Candidate.Evidence.Included {
            Text("基準残高に反映済み")
          } else if row.Candidate.Fact.Confidence == "unknown" {
            Text("未確認 ・ 残高に含めません")
          } else if review.After.closing(row.Candidate.Fact.Date) == "期間外" {
            Text("期間外 ・ 残高に含めません")
          }
        }
      }
    }
    ForecastImpact(
      dates: balanceMode ? [date] : review.dates, before: review.Before, after: review.After)
  }
}
struct ForecastImpact: View {
  @State private var showDates = false
  let dates: [String]
  let before, after: FactInput.Scenario
  private var dueDates: [String] {
    Set(
      ((before.Forecast.Days ?? []) + (after.Forecast.Days ?? [])).filter { $0.Additional > 0 }.map(
        \.Date)
    ).sorted()
  }
  private func amount(_ scenario: FactInput.Scenario, _ day: String, cumulative: Bool = false) -> String {
    guard let row = scenario.Forecast.Days?.first(where: { $0.Date == day }) else { return "期間外" }
    if cumulative { return row.Cumulative.map(yen) ?? "未記録" }
    return yen(row.Additional)
  }
  var body: some View {
    Section("日末残高 ・ 反映前 → 反映後") {
      if dates.isEmpty { Text("日付が未確認のため変更はありません。") }
      ForEach(dates, id: \.self) { d in
        Text(d + "　" + before.closing(d) + " → " + after.closing(d))
      }
    }
    if let a = before.Funding, let b = after.Funding, let last = after.Forecast.Periods?.last {
      Section("必要な追加手取り ・ 反映前 → 反映後") {
        if let old = before.Forecast.Periods?.last, old.End != last.End {
          Text("反映前　" + old.End + "まで　" + yen(a.Total))
          Text("反映後　" + last.End + "まで　" + yen(b.Total))
        } else {
          Text(last.End + " まで　" + yen(a.Total) + " → " + yen(b.Total)).bold()
        }
        Text("最初の補填期限　" + a.deadline + " → " + b.deadline)
        if let increase = after.firstIncrease(from: before) {
          Text(increase.date + " までに反映前より " + yen(increase.extra) + " 多く必要です。").bold()
        } else if before.Forecast.Days?.first?.Date != after.Forecast.Days?.first?.Date {
          Text("予測開始日が異なるため、累計額はそれぞれの開始日から集計しています。").font(.caption)
        }
        Text("見込み入金　" + String(a.EstimatedIncomes) + "件 → " + String(b.EstimatedIncomes) + "件")
        if let old = before.Unknown, let next = after.Unknown {
          Text("残高に含めていない入出金　" + String(old.count) + "件 → " + String(next.count) + "件")
          if old.count > 0 { Text("反映前　" + old.detail).font(.caption) }
          if next.count > 0 { Text("反映後　" + next.detail).font(.caption) }
        }
        Text("予算を含む日末残高で計算し、同じ不足は一度だけ数えます。").font(.caption)
        if !(before.Undated ?? [:]).isEmpty || !(after.Undated ?? [:]).isEmpty {
          Text("未配分の予算は対象外です。")
        }
        if a.Total > 0 || b.Total > 0 {
          Button {
            showDates.toggle()
          } label: {
            HStack {
              Text("期限ごとの追加手取り")
              Spacer()
              Image(systemName: showDates ? "chevron.up" : "chevron.down").accessibilityHidden(true)
            }.contentShape(Rectangle())
          }.accessibilityValue(showDates ? "展開中" : "折りたたみ中")
          if showDates {
            ForEach(dueDates, id: \.self) { d in
              VStack(alignment: .leading, spacing: 4) {
                Text(d + "　" + amount(before, d) + " → " + amount(after, d))
                Text("累計　" + amount(before, d, cumulative: true) + " → " + amount(after, d, cumulative: true)).font(.caption)
              }
            }
          }
        }
      }
    }
    if let a = before.Funding, let b = after.Funding, a.EstimatedIncomes + b.EstimatedIncomes > 0 {
      Section("見込み入金をすべて除いた場合 ・ 反映前 → 反映後") {
        if let old = before.WithoutIncome, let next = after.WithoutIncome {
          Text("必要な追加手取り　" + yen(old.Total) + " → " + yen(next.Total)).bold()
          Text("最初の補填期限　" + old.deadline + " → " + next.deadline)
          Text("確定した入金と見込みの支出は計算に含めます。").font(.caption)
        } else {
          Text("見込み入金を除いた集計がありません。")
        }
      }
    }
    Section("期末残高と最大不足額 ・ 予算込み") {
      ForEach(after.Forecast.Periods ?? [], id: \.End) { p in
        VStack(alignment: .leading, spacing: 4) {
          Text(p.End + "　" + before.closing(p.End) + " → " + after.closing(p.End))
          if let before = before.Forecast.Periods?.first(where: { $0.End == p.End }) {
            Text("最大不足　" + yen(before.MaxGap) + " → " + yen(p.MaxGap)).font(.footnote)
          }
          if !p.FirstGap.isEmpty { Text("反映後の最初の不足日　" + p.FirstGap).font(.footnote) }
        }
      }
    }
  }
}

struct SavedForecast: View {
  let current: FactInput.Scenario
  @State private var expanded = false
  var body: some View {
    let periods = current.Forecast.Periods ?? []
    let deadlines = (current.Forecast.Days ?? []).filter { $0.Additional > 0 }
    if let first = periods.first, let last = periods.last {
      Text("反映時点の見通し　" + first.Start + " 〜 " + last.End).font(.subheadline)
      if let funding = current.Funding {
        Text("必要な追加手取り　" + yen(funding.Total)).bold()
        Text("最初の補填期限　" + funding.deadline)
        Text("見込み入金 " + String(funding.EstimatedIncomes) + "件を含む、補填前の残高です。").font(.caption)
      } else {
        Text("保存時の集計がありません。期限別の内訳は日別予測から確認できます。").font(.caption)
      }
      if let u = current.Unknown {
        Text("残高に含めていない入出金　" + String(u.count) + "件")
        if u.count > 0 { Text(u.detail).font(.caption) }
      } else {
        Text("保存時の未確認件数は記録されていません。").font(.caption)
      }
      if !(current.Undated ?? [:]).isEmpty { Text("未配分の予算は対象外です。") }
      if !deadlines.isEmpty {
        Button("期限ごとの追加手取り") { expanded.toggle() }
          .accessibilityValue(expanded ? "展開中" : "折りたたみ中")
        if expanded {
          ForEach(deadlines, id: \.Date) { d in
            VStack(alignment: .leading) {
              Text(d.Date + " までに追加 " + yen(d.Additional))
              if let total = d.Cumulative { Text("累計　" + yen(total)).font(.caption) }
            }
          }
        }
      }
      if let funding = current.Funding, funding.EstimatedIncomes > 0 {
        if let alt = current.WithoutIncome {
          Text("見込み入金を除いた必要手取り　" + yen(alt.Total)).bold()
          Text("除外時の最初の期限　" + alt.deadline)
        } else {
          Text("見込み入金を除いた集計は保存されていません。").font(.caption)
        }
      }
      ForEach(periods, id: \.End) { p in
        LabeledContent(p.End + " の残高見込み", value: current.closing(p.End))
      }
    }
  }
}
