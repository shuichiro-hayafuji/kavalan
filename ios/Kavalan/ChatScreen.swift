import SwiftUI

struct ChatScreen: View {
  private struct Line: Identifiable {
    let id = UUID()
    let text: String
    var user = false
    var reply: BudgetChat.Reply?
    var saved: BudgetChat.Saved?
  }
  @Environment(\.dismiss) private var dismiss
  @Environment(\.scenePhase) private var scenePhase
  @State private var session = BudgetChat()
  @State private var lines = [Line]()
  @State private var question = ""
  @State private var busy = false
  @State private var error = ""
  @State private var recoverQuestion = false
  @State private var lookup: BudgetChat.Lookup?
  @State private var pending: BudgetChat.Selection?
  @State private var cash: Cash?
  @State private var flow = false
  @State private var pendingQuestion = ""
  @State private var reaskPending = false
  @State private var restoredQuestion = false
  @State private var chatPending: FactInput.PendingTarget?
  @State private var trialDraft: BudgetChat.TrialDraft?
  @State private var serviceEnd: BudgetChat.ServiceEnd?
  @State private var scheduleSaved = false
  @State private var distinct: [String: FundingPreview] = [:]
  @State private var ready = false
  @State private var usesPlan = false
  @State private var grant: BudgetChat.Grant?
  @State private var code = ""
  @FocusState private var typing: Bool
  @State private var recent: [BudgetChat.Recent]?
  @ViewBuilder private var previousConsultations: some View {
    Button(recent == nil ? "前の相談を続ける" : "相談一覧を閉じる") {
      if recent != nil { recent = nil } else { Task { await loadRecent() } }
    }.disabled(!enabled || !question.isEmpty)
    if let recent {
      if recent.isEmpty { Text("この家計で再開できる相談はありません。").font(.footnote) }
      ForEach(recent) { item in
        Button {
          guard let cash else { return }
          do {
            session = try item.resume(version: cash.Version)
            lines = [Line(text: "「" + item.Title + "」の続きです。前の回答はここには表示されません。")]
            self.recent = nil
          } catch { self.error = error.localizedDescription }
        } label: {
          VStack(alignment: .leading) {
            Text(verbatim: item.Title)
            if let deadline = item.deadline {
              Text("\(item.Revision)往復 · \(deadline.formatted(date: .abbreviated, time: .shortened))まで").font(.caption)
            }
          }
        }.disabled(!enabled || !question.isEmpty).accessibilityIdentifier("resumeConsultation")
      }
    }
  }
  private func loadRecent() async {
    guard enabled, let cash else { return }
    busy = true
    defer { busy = false }
    do { recent = try await BudgetChat.recent(version: cash.Version) }
    catch { self.error = error.localizedDescription }
  }
  private var outdatedExpense: Bool {
    session.last?.canRecheckExpense == true && session.last?.Version != cash?.Version
  }
  private var enabled: Bool { ready && !busy && pending == nil && error.isEmpty }
  var body: some View {
    NavigationStack {
      VStack(spacing: 0) {
        if let cash {
          Button {
            flow = true
          } label: {
            HStack {
              Text((cash.InputNotice?.BalanceOnly == true ? "" : "予算込み ・ ") + cash.alert)
              Spacer()
              Image(systemName: "chevron.right")
            }.font(.footnote).padding(12)
          }.disabled(busy || pending != nil).background(Color.teal.opacity(0.08))
        }
        ScrollViewReader { proxy in
          ScrollView {
            VStack(alignment: .leading, spacing: 18) {
              if API.ownerSession {
                if ready {
                  #if DEBUG && targetEnvironment(simulator) && DEVICE_TRIAL
                    Text("端末での模擬相談です。外部AIには送信しません。").font(.caption)
                  #else
                    Text("質問・会話履歴と必要な記録をChatGPTに送ります。").font(.caption).foregroundStyle(.secondary)
                  #endif
                  if lines.isEmpty && !restoredQuestion { previousConsultations }
                }
              } else if usesPlan {
                if grant == nil {
                  connection
                } else {
                  Text("ChatGPT契約枠 ・ 架空データ専用").font(.caption).foregroundStyle(.secondary)
                }
              } else if ready {
                Text("ローカルの模擬応答 ・ 架空データ専用").font(.caption).foregroundStyle(.secondary)
              }
              if let notice = cash?.InputNotice { Text(notice.Detail).font(.footnote) }
              if !API.ownerSession && lines.isEmpty && ready && !restoredQuestion { examples }
              ForEach(lines) { line in
                if line.user {
                  HStack {
                    Spacer(minLength: 25)
                    Text(verbatim: line.text).padding(12).background(
                      Color.teal.opacity(0.12), in: RoundedRectangle(cornerRadius: 20))
                  }
                } else {
                  if let windows = line.reply?.FactWindows {
                    ForEach(windows, id: \.End) { window in
                      FactWindowView(window: window)
                    }
                  }
                  if let checks = line.reply?.BudgetChecks, !checks.isEmpty {
                    ChatBudgetChecks(checks: checks)
                  }
                  Text(verbatim: line.text).textSelection(.enabled)
                  if let saved = line.saved { BudgetReceipt(saved: saved, version: cash?.Version, editPending: pendingEditor(saved.Version)) }
                  if let reply = line.reply {
                    response(reply, current: line.id == lines.last?.id, lineID: line.id)
                  }
                }
              }
              if outdatedExpense, let rows = session.last?.ExpensePlans, error.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                  Text("家計が更新されました").bold()
                  Text("同じ支払日と期限で再試算する支出を選んでください。").font(.footnote)
                  if recoverQuestion {
                    Text("質問は入力欄に残しました。自動では再送しません。").font(.footnote)
                    if usesPlan { Text("外部AIが質問を受け取ったか確認できません。").font(.footnote) }
                  }
                  ForEach(rows.indices.dropFirst(), id: \.self) { index in
                    Button(yen(rows[index].Amount) + "の支出を再試算") {
                      Task { await refreshExpense(index) }
                    }.buttonStyle(.bordered).disabled(!enabled)
                  }
                }.padding(12).background(Color.teal.opacity(0.08), in: RoundedRectangle(cornerRadius: 14))
              }
              if busy { ProgressView(pending == nil ? "確認しています" : "予算に反映しています") }
              if !error.isEmpty {
                Text(error).foregroundStyle(.red)
                if let pending {
                  Button("反映結果を確認") { Task { await apply(pending) } }.disabled(busy)
                } else {
                  if let lookup {
                    Button("作成済みの回答を確認") { Task { await retrieve(lookup) } }.disabled(busy)
                    Text("質問は再送しません。回答は作成後15分間、家計の更新前まで確認できます。").font(.caption)
                  }
                  if recoverQuestion {
                    Text("新しい相談には質問だけを引き継ぎます。前の会話に依存する条件は送信前に補ってください。")
                  }
                  Button(recoverQuestion ? "質問を残して相談し直す" : "最新の予算で相談し直す") { Task { await start() } }.disabled(busy)
                }
              }
              Color.clear.frame(height: 1).id("end")
            }.frame(maxWidth: .infinity, alignment: .leading).padding()
          }.scrollDismissesKeyboard(.interactively)
            .onChange(of: outdatedExpense) { _, changed in
              if changed { proxy.scrollTo("end", anchor: .bottom) }
            }
            .onChange(of: lines.count) { _, _ in proxy.scrollTo("end", anchor: .bottom) }
            .onChange(of: busy) { _, _ in proxy.scrollTo("end", anchor: .bottom) }
            .onChange(of: typing) { _, focused in
              if focused { proxy.scrollTo("end", anchor: .bottom) }
            }
        }
        if restoredQuestion {
          Text("質問を入力欄に戻しました。送信前に質問の期限を確認し、必要な条件を補ってください。")
            .font(.footnote).padding(.horizontal).accessibilityIdentifier("restoredQuestion")
        }
        HStack(alignment: .bottom) {
          TextField("予算について相談する", text: $question, axis: .vertical).lineLimit(1...6).focused(
            $typing
          ).disabled(!enabled || outdatedExpense).accessibilityIdentifier("question")
          Button {
            Task { await send(question) }
          } label: {
            Image(systemName: "arrow.up.circle.fill").font(.title)
          }.accessibilityLabel("送信").disabled(
            !enabled || outdatedExpense || question.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }.padding(12).background(.thinMaterial, in: RoundedRectangle(cornerRadius: 22)).padding(
          .horizontal
        ).padding(.vertical, 8)
      }.navigationTitle("予算を相談").navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) {
            Button("閉じる") { dismiss() }.disabled(busy || pending != nil)
          }
          ToolbarItem(placement: .primaryAction) {
            Button("新しい相談") {
              question = ""
              restoredQuestion = false
              recoverQuestion = false
              Task { await start() }
            }.disabled(busy || pending != nil)
          }
        }
        .interactiveDismissDisabled(busy || pending != nil)
        .onChange(of: scenePhase) { _, phase in
          if phase == .active && session.last?.canRecheckExpense == true && enabled {
            Task { await checkExpenseVersion() }
          }
        }
        .task { if !ready && lines.isEmpty { await start() } }
        .sheet(item: $chatPending, onDismiss: {
          defer { pendingQuestion = "" }
          if reaskPending {
            question = pendingQuestion
            restoredQuestion = !question.isEmpty
            reaskPending = false
            Task { await start() }
          }
        }) { target in
          FactScreen(pendingTarget: target, onDraftSaved: { reaskPending = true }, onReask: { reaskPending = true })
        }
        .sheet(item: $trialDraft, onDismiss: {
          if scheduleSaved {
            scheduleSaved = false
            Task { await start() }
          }
        }) { draft in
          FactScreen(trialDraft: draft, onDraftSaved: { scheduleSaved = true })
        }
        .sheet(item: $serviceEnd, onDismiss: {
          if scheduleSaved {
            scheduleSaved = false
            Task { await start() }
          }
        }) { end in
          if let cash {
            let basis = FactInput.Basis(
              Version: end.Version, Start: cash.start, End: cash.end,
              Balance: .init(AsOf: cash.Balance.AsOf, Source: cash.Balance.Source, Yen: cash.Balance.Yen),
              Items: nil)
            BillingScreen(basis: basis, recurring: true, serviceEnd: end, onPaySaved: { scheduleSaved = true })
          }
        }
        .sheet(isPresented: $flow, onDismiss: {
          Task {
            do {
              let latest = try await Cash.load()
              if latest.Version != cash?.Version {
                if session.last?.canRecheckExpense == true { cash = latest } else { await start() }
              }
            } catch { self.error = error.localizedDescription }
          }
        }) { if let cash { CashScreen(initial: cash) } }
    }
  }
  @ViewBuilder private var connection: some View {
    #if targetEnvironment(simulator)
      Text("Macと接続して予算を相談").font(.headline)
      Text("同じMacのブラウザで「iPhoneシミュレータと接続」を開き、予算相談用のコードを発行してください。")
      Text("15分間、ChatGPTの契約枠を使います。送信すると質問、会話履歴、照会した家計情報と試算結果がOpenAIに送られます。架空データだけでお試しください。").font(
        .footnote)
      SecureField("8桁の接続コード", text: $code).keyboardType(.numberPad).textFieldStyle(.roundedBorder)
      Button("接続する") {
        Task {
          guard !busy else { return }
          busy = true
          error = ""
          do {
            grant = try await BudgetChat.connect(code)
            ready = true
          } catch { self.error = error.localizedDescription }
          code = ""
          busy = false
        }
      }.buttonStyle(.borderedProminent).disabled(busy || code.count != 8)
    #else
      Text("ChatGPT連携中の相談には、接続したMacのブラウザを使用してください。")
    #endif
  }
  @ViewBuilder private var examples: some View {
    Text("何を優先しますか？").font(.title2.bold())
    if let gaps = cash?.BudgetGaps,
      gaps.contains(where: { gap in
        gap.Category.isEmpty || ["食費", "日用品", "交際費"].allSatisfy { name in
          gaps.contains { $0.Category == name && $0.Start <= gap.Start && gap.Start <= $0.End }
        }
      })
    {
      let example = "未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円"
      Button(example) { Task { await send(example) } }.buttonStyle(.bordered).disabled(!enabled)
    }
    if cash?.AwaitingExpenses != nil {
      let question = "確認待ちの支出を含めると副業はいつまでにいくら必要？"
      Button(question) { Task { await send(question) } }.buttonStyle(.bordered).disabled(!enabled)
    }
    if cash?.CardRisk != nil {
      let question = "未確認分を別払いにして見込み入金も除くと副業はいくら必要？"
      Button(question) { Task { await send(question) } }.buttonStyle(.bordered).disabled(!enabled)
    }
    Text("変更したい費目と金額を入力してください。試算しただけでは予算は変わりません。").font(.subheadline)
    ForEach(
      [
        "食費を維持して日用品と交際費にいくら使える？",
        "食費を維持して、交際費は副業なしでいくら使える？", "食費は1日いくら使える？", "食費を1日1,200円にしたい", "翌月の交際費の予算と方針は？",
        "未設定の食費を1日1,200円で試算", "未設定の交通費を4,800円で試算", "未配分の予算を確認", "確保済みの予算を変更", "日割り・一括の予算を変更", "今月と翌月の食費を比べて", "今月と翌月の購入実績とカード引落を比べて",
        "今月の購入実績と資金移動を比べて", "今月と翌月の購入実績と資金移動を比べて",
        "今月と翌月の継続支出を比べて", "次に増額する支出は？",
        "食費を1日1,200円にして交際費で調整",
        "食費は維持して、交際費を14800円に",
        "4月15日からの交際費を14800円に",
        "副業はいつ必要？", "4月12日に副業の手取り3,000円が入ったらあといくら必要？",
        "食費で外食に1200円使っていい？", "4月14日に食費で1200円買う。カード引落は5月10日", "4月15日から4月16日までの給与の照合結果は？",
        "見込み入金をすべて除くと副業はいくら必要？",
      ], id: \.self
    ) { example in
      Button(example) { Task { await send(example) } }.buttonStyle(.bordered).disabled(!enabled)
    }
  }
  @ViewBuilder private func response(_ r: BudgetChat.Reply, current: Bool, lineID: UUID)
    -> some View
  {
    if let sources = r.Sources {
      DisclosureGroup("照会と試算（\(sources.count)件）") {
        VStack(alignment: .leading, spacing: 10) {
          Text(r.disclosureText)
          ForEach(sources.indices, id: \.self) { i in
            let source = sources[i]
            VStack(alignment: .leading, spacing: 2) {
              Text("\(i+1). \(source.Title)").bold()
              Text(verbatim: source.Scope)
              Text(verbatim: source.Detail).foregroundStyle(.secondary)
              if let query = source.FactQuery { FactEvidence(version: r.Version, query: query, editPending: pendingEditor(r.Version, lineID)) }
            }
          }
        }.frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, 6)
      }.font(.footnote)
    }
    if let rows = r.ExpensePlans {
      ExpenseSchedules(rows: rows, version: r.Version,
        canOpen: current && enabled && question.isEmpty && cash?.Version == r.Version
      ) { trialDraft = $0 }
    }
    if let rows = r.Spending {
      ForEach(rows.indices, id: \.self) { i in SpendingCard(row: rows[i]) }
    }
    if let pairs = r.BudgetPairs {
      ForEach(pairs.indices, id: \.self) { i in BudgetPairCard(pair: pairs[i]) }
    }
    if let rooms = r.Rooms {
      ForEach(rooms.indices, id: \.self) { i in SpendingRoomCard(room: rooms[i], version: r.Version, editPending: pendingEditor(r.Version, lineID)) }
      if current && rooms.count == 1 && (r.Proposals ?? []).isEmpty {
        ForEach(rooms[0].previewChoices, id: \.self) { choice in
          Button(choice) { Task { await send(choice) } }.buttonStyle(.bordered).disabled(
            !enabled || !question.isEmpty)
        }
      }
    }
    if current && !r.followUpChoices.isEmpty {
      ForEach(r.followUpChoices, id: \.self) { choice in
        Button(choice) { Task { await send(choice, keepInput: r.ExpenseHeld == true && !question.isEmpty) } }.buttonStyle(.bordered).disabled(
          !enabled || (!question.isEmpty && r.ExpenseHeld != true))
      }
    }
    if current, let ends = r.ServiceEnds {
      ForEach(ends) { end in
        if end.Question.isEmpty {
          Button(end.Category + "の最終利用日を確認") { serviceEnd = end }
            .buttonStyle(.bordered).disabled(!enabled || !question.isEmpty || cash?.Version != end.Version)
        } else {
          Text(end.Category + "　" + end.Question).font(.footnote)
        }
      }
    }
    if let options = r.Proposals {
      ForEach(options.indices, id: \.self) { i in
        let diff = options[i].Result
        if !diff.Differences.isEmpty {
          let label = r.Reallocated == true ? (i == 0 ? "元の配分" : "最新の配分") : nil
          if let label { Text(label).font(.headline) }
          BudgetCard(diff: diff, version: cash?.Version, editPending: pendingEditor(diff.Version, lineID)) {
            if current && session.last?.Version == r.Version && session.revision == r.Revision {
              if (r.Funding ?? []).isEmpty {
                let label = options.count == 1 ? "この案" : String(i + 1) + "案目"
                Button(label + "の入金期限を確認") {
                  Task { await send(label + "だと副業はいくら必要？") }
                }.buttonStyle(.bordered).disabled(!enabled || !question.isEmpty)
              }
              if let changes = r.Funding?.first?.Delays, !changes.isEmpty {
                Text("入金の除外・延期は試算だけに使います。").font(.footnote)
              }
              if let plan = r.Funding?.first, plan.BudgetPreview == true,
                plan.TrialNet != nil || plan.HeldTrial != nil || !(plan.Moves ?? []).isEmpty || !(plan.Delays ?? []).isEmpty
              {
                Text("反映するのは予算だけです。仮の副業入金とカードの引落は登録されません。")
                  .font(.footnote).foregroundStyle(.secondary)
              }
              Button(label.map { $0 + "を反映" } ?? (r.Rechecked == true ? "再試算した案を反映" : "予算に反映")) {
                if let selection = session.choose(i) { Task { await apply(selection) } }
              }.buttonStyle(.borderedProminent).disabled(!enabled)
            }
          }
        }
      }
    }
    if let plans = r.Funding {
      ForEach(plans.indices, id: \.self) { i in
        let key = lineID.uuidString + "-" + String(i)
        let result = distinct[key] ?? plans[i]
        let shifted = result.BudgetPreview == true && !(result.Moves ?? []).isEmpty
        let after = shifted ? "変更案・カード振替後" : "変更案"
        if result.BudgetPreview != true && result.Through == nil && current && cash?.Version == result.Version {
          TrialCheck(plan: result) { distinct[key] = $0 }.disabled(!enabled)
          if let draft = result.TrialIncome, result.DistinctTrial == true, plans.count == 1 {
            Button("副業の入金候補を確認") { trialDraft = draft }
              .buttonStyle(.bordered).disabled(!enabled || !question.isEmpty || draft.Version != cash?.Version)
          }
        }
        if (result.BudgetPreview == true || (result.Through != nil && result.IncludeAwaitingExpenses != true)) && current {
          if !(result.Delays ?? []).isEmpty {
            Button("入金の仮定を解除") { Task { await send("入金の仮定を解除") } }
              .buttonStyle(.bordered).disabled(!enabled || !question.isEmpty)
          }
          FundingDatePicker(result: result) { message in
            Task { await send(message) }
          }.disabled(!enabled || !question.isEmpty)
        }
        let trial = result.Through != nil && result.TrialNet != nil
        let original = shifted ? "変更案・カード振替前" : (trial ? "副業の仮入金を含む予算" : "現行予算")
        if let through = result.Through {
          Text(through + (result.IncludeAwaitingExpenses == true ? " までの資金繰り" : " の引落までの資金繰り")).bold()
          if let summary = result.trialSummary { Text(summary) }
          if let held = result.HeldTrial { Text("同日同額の入金があるため" + yen(held) + "は保留中です。") }
        }
        if !result.AvailableFrom.isEmpty && (result.Through != nil || (result.TrialNet == nil && result.HeldTrial == nil)) {
          GroupBox("最短入金日　" + result.AvailableFrom) {
            split(result.Current, original)
            if result.BudgetPreview == true || result.ExcludeEstimatedIncome {
              split(result.Proposed, result.BudgetPreview == true ? after : "見込み入金を除外")
            }
          }
        }
        if let relief = result.reliefSummary { Text(relief) }
        if let change = result.FirstIncrease {
          Text(change.summary(shifted ? "カード振替前" : (trial ? "見込み入金を含む場合" : "現行"))).bold()
        }
        FundingExclusions(result: result, editPending: pendingEditor(result.Version, lineID))
        funding(result.Current, trial ? original : (shifted ? "変更案・カード振替前" : "現在の予算"))
        if result.BudgetPreview == true || (result.TrialNet != nil && !trial) || result.pendingSummary != nil
          || result.ExcludeEstimatedIncome
          || !(result.Delays ?? []).isEmpty
          || !(result.Moves ?? []).isEmpty
        {
          if !trial, let summary = result.trialSummary {
            Text(summary)
            Text(result.remainingSummary)
          }
          if let summary = result.pendingSummary { Text(summary) }
          if result.ExcludeEstimatedIncome { Text(result.exclusionSummary) }
          if result.TrialNet != nil || result.ExcludeEstimatedIncome || result.pendingSummary != nil {
            Text(result.comparisonSummary).bold()
          }
          ForEach((result.Delays ?? []).indices, id: \.self) { j in
            if let delay = result.Delays?[j] { Text(delay.description) }
          }
          let moves = result.Moves ?? []
          ForEach(moves, id: \.BudgetID) { m in
            if let category = result.MoveCategories?[m.BudgetID] { Text(category).bold() }
            Text(m.Payment + " 引落　" + yen(m.Amount) + " ＋ 手数料" + yen(m.Fee))
          }
          let proposedLabel = result.IncludeAwaitingExpenses == true ? "確認待ちの支出を含む" : "見込み入金を除外"
          funding(result.Proposed, result.Through != nil ? proposedLabel : (result.BudgetPreview == true ? after : "変更後"))
        }
      }
    }
    if current, let draft = r.DelayIncome {
      Button("入金日の訂正候補を確認") { trialDraft = draft }
        .buttonStyle(.bordered).disabled(!enabled || !question.isEmpty || cash?.Version != draft.Version)
    }
    if current, let draft = r.TrialIncome {
      Button("副業の入金候補を確認") { trialDraft = draft }
        .buttonStyle(.bordered).disabled(!enabled || !question.isEmpty || cash?.Version != draft.Version)
    }
    if let answers = r.Advice {
      ForEach(answers.indices, id: \.self) { i in
        let a = answers[i]
        GroupBox(a.Category + " ・ " + yen(a.Amount)) {
          VStack(alignment: .leading, spacing: 8) {
            Text("利用 " + a.Use + "　支払い " + a.Payment)
            if let reserved = a.DailyBeforeUse, reserved > 0 {
              Text("購入前日までの日割り分 " + yen(reserved) + " を確保しています。")
            }
            Text("予算残 " + yen(a.Remaining) + " → " + yen(a.After))
            Text("支払日残高 " + yen(a.BeforePaymentBalance) + " → " + yen(a.PaymentBalance))
            if a.PriorGap > 0 { Text("購入前の不足は最大 " + yen(a.PriorGap)) }
            if !a.FirstGap.isEmpty { Text("購入日以降の最初の不足 " + a.FirstGap + " ・ " + yen(a.Gap)) }
            if a.DebitFirstGap > 0 { Text("出金が先なら " + yen(a.DebitFirstGap) + "不足") }
            if let scope = a.PolicyScope { Text(scope) }
            if !a.Policy.isEmpty { Text("方針　" + a.Policy) }
            if let later = a.Later {
              if let scope = later.PolicyScope { Text("延期後　" + scope + "　" + later.Policy) }
              Text(
                later.Date + " に延期すると支払日残高 " + yen(later.PaymentBalance) + "（給与"
                  + (later.Confidence == "confirmed" ? "確定" : "見込み") + "）")
            }
          }.font(.subheadline).frame(maxWidth: .infinity, alignment: .leading)
        }
      }
    }
  }
  private func split(_ plan: Cash.Plan, _ label: String) -> some View {
    VStack(alignment: .leading, spacing: 4) {
      Text(label).bold()
      LabeledContent("前日までに別途必要", value: yen(plan.BeforeAvailable))
      LabeledContent("当日以降の追加手取り", value: yen(plan.Total - plan.BeforeAvailable))
    }.font(.footnote).padding(.vertical, 5)
  }
  @ViewBuilder private func funding(_ plan: Cash.Plan, _ label: String) -> some View {
    GroupBox(label + " ・ 必要な手取り " + yen(plan.Total)) {
      VStack(alignment: .leading, spacing: 8) {
        Deadlines(plan: plan)
        ForEach(plan.DebitRisks ?? [], id: \.Date) { d in
          Text(d.Date + " は出金が先なら " + yen(d.Additional) + "不足")
        }
      }.font(.footnote).frame(maxWidth: .infinity, alignment: .leading)
    }
  }
  private func pendingEditor(_ version: String, _ lineID: UUID? = nil) -> ((String) -> Void)? {
    guard enabled, question.isEmpty, cash?.Version == version else { return nil }
    return { key in
      pendingQuestion = ""
      if let lineID, let index = lines.firstIndex(where: { $0.id == lineID }), index > 0, lines[index - 1].user {
        pendingQuestion = lines[index].reply?.ReaskQuestion ?? lines[index - 1].text
      }
      chatPending = .init(id: key, version: version, fromChat: true)
    }
  }
  private func start() async {
    guard !busy, pending == nil else { return }
    busy = true
    defer { busy = false }
    ready = false
    lookup = nil
    let errorBeforeRestart = error
    usesPlan = false
    recent = nil
    code = ""
    error = ""
    lines = []
    distinct = [:]
    session = BudgetChat()
    cash = nil
    do {
      if API.ownerSession {
        guard try await BudgetChat.ownerReady() else { throw API.Issue("ChatGPTに接続していません。") }
        usesPlan = true
      } else {
        usesPlan = try await BudgetChat.usesPlan()
      }
      if !usesPlan || !errorBeforeRestart.isEmpty { grant = nil }
      cash = try await Cash.load()
      ready = API.ownerSession || !usesPlan || grant != nil
      recoverQuestion = false
    } catch { self.error = error.localizedDescription }
  }
  private func checkExpenseVersion() async {
    guard enabled, session.last?.canRecheckExpense == true else { return }
    busy = true
    defer { busy = false }
    do { cash = try await Cash.load() } catch { self.error = error.localizedDescription }
  }
  private func refreshExpense(_ index: Int) async {
    guard enabled, outdatedExpense else { return }
    busy = true
    defer { busy = false }
    do {
      let next = try await session.recheckExpense(index)
      let latest = try await Cash.load()
      guard let answer = next.last, answer.Version == latest.Version else {
        throw API.Issue("再試算中に家計が更新されました。")
      }
      cash = latest
      session = next
      recoverQuestion = false
      lines.append(Line(text: answer.Text, reply: answer))
      if next.id.isEmpty { error = "最新の家計で相談し直してください。" }
    } catch { self.error = "再試算できませんでした。最新の家計で相談し直してください。" }
  }
  private func send(_ text: String, keepInput: Bool = false) async {
    guard enabled, !outdatedExpense else { return }
    busy = true
    defer { busy = false }
    typing = false
    restoredQuestion = false
    if !keepInput { question = "" }
    lines.append(Line(text: text, user: true))
    do {
      if API.ownerSession {
        guard let cash else { throw API.Issue("家計を確認してください。") }
        if !session.id.isEmpty { try await session.verifyOwner(version: cash.Version) }
      }
      session = try await session.prepare(text, grant: grant)
      try Task.checkCancellation()
      let id = UUID().uuidString
      if let cash {
        lookup = BudgetChat.Lookup(ThreadID: session.id, RequestID: id, Version: cash.Version, Revision: session.revision + 1)
      }
      let next = try await session.ask(text, grant: grant, requestID: id, expectedVersion: cash?.Version)
      guard let answer = next.last, answer.Version == cash?.Version else {
        throw API.Issue("予算が更新されました。最新の記録でやり直してください。", conflict: true)
      }
      lookup = nil
      session = next
      lines.append(Line(text: answer.Text, reply: answer))
    } catch {
      if !keepInput { question = text }
      recoverQuestion = true
      let delivery = usesPlan && lookup != nil
        ? "外部AIが質問を受け取ったか確認できません。" : "この質問は外部AIに送信していません。"
      if (error as? API.Issue)?.conflict == true {
        lookup = nil
        if session.last?.canRecheckExpense == true, let latest = try? await Cash.load(),
          latest.Version != session.last?.Version, lines.last?.user == true {
          lines.removeLast()
          cash = latest
          return
        }
      }
      let reason = (error as? API.Issue)?.errorDescription ?? "回答を取得できませんでした。"
      self.error = reason + delivery + "今回の質問で家計は変更されていません。自動で再送しません。"
    }
  }
  private func retrieve(_ key: BudgetChat.Lookup) async {
    guard !busy, pending == nil, recoverQuestion else { return }
    busy = true
    defer { busy = false }
    do {
      let next = try await session.retrieve(key, grant: grant)
      guard let answer = next.last, answer.Version == cash?.Version else {
        throw API.Issue("家計が更新されました。")
      }
      session = next
      lookup = nil
      question = ""
      recoverQuestion = false
      error = ""
      lines.append(Line(text: answer.Text, reply: answer))
    } catch {
      self.error = "回答を確認できませんでした。質問は再送していません。"
    }
  }
  private func apply(_ selection: BudgetChat.Selection) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    error = ""
    pending = selection
    typing = false
    do {
      let result = try await BudgetChat.apply(selection)
      pending = nil
      session = BudgetChat()
      let changes = result.Differences.map {
        if let hold = $0.Hold {
          if $0.Delta != 0 {
            let summary = $0.Start + " からの" + $0.Category + "を総額" + yen($0.After) + "に変更しました。"
            return summary + "残額は" + yen(hold.Remaining) + "です（" + (hold.allocation ?? "残額を確保") + "）。"
          }
          if let allocation = hold.allocation {
            return $0.Start + " からの" + $0.Category + "の残り" + yen(hold.Remaining) + "の配分を変更しました。変更後は" + allocation + "です。"
          }
          return hold.Date + " に" + $0.Category + "の残り" + yen(hold.Remaining) + "を確保しました。"
        }
        let action = $0.New == nil ? "に反映しました。" : "で追加しました。"
        return $0.Start + " からの" + $0.Category + "を" + yen($0.After) + action
      }.joined(separator: "\n")
      lines.append(Line(text: changes + "\n続けて入力すると新しい相談になります。", saved: result))
      cash = nil
      do { cash = try await Cash.load() } catch { self.error = "反映済みです。最新の資金繰りを再取得してください。" }
    } catch let e as API.Issue {
      pending = nil
      guard e.conflict else { error = e.localizedDescription; return }
      do {
        let next = try await BudgetChat.recheck(selection)
        let latest = try await Cash.load()
        guard let answer = next.last, answer.Version == latest.Version else {
          throw API.Issue("再試算中に家計が変わりました。最新の記録で相談し直してください。")
        }
        cash = latest
        session = next
        lines.append(Line(text: answer.Text, reply: answer))
        if next.id.isEmpty { error = "最新の内容で新しい相談を始めてください。" }
      } catch { self.error = error.localizedDescription }
    } catch { self.error = "通信が途切れました。同じ操作で結果を確認してください。" }
  }
}

private struct BudgetCard<Actions: View>: View {
  let diff: BudgetChat.Comparison
  let version: String?
  var editPending: ((String) -> Void)? = nil
  @ViewBuilder let actions: () -> Actions
  var body: some View {
    GroupBox("予算案の比較") {
      VStack(alignment: .leading, spacing: 10) {
        if let daily = diff.Daily {
          Text("日割りの対象　" + daily.Start + " 〜 " + daily.End).font(.caption)
          Text(daily.formula).monospacedDigit()
          if let o = daily.Offset {
            Text("日額だけを変えた場合の追加手取り　" + yen(o.DailyOnly.Total))
            Text(o.Category + "の減額　" + yen(o.Reduction)).bold()
            Text(o.Payment + " の支払いより前に必要な手取り　" + yen(o.BeforePayment))
          }
        }
        let starts = Set(diff.Differences.map(\.Start)).sorted()
        if starts.count > 1 && diff.Differences.allSatisfy({ $0.New != nil }) {
          ForEach(starts, id: \.self) { start in
            let rows = diff.Differences.filter { $0.Start == start }
            let total = rows.reduce(0) { $0 + $1.After }
            DisclosureGroup(start + " 〜 " + (rows.first?.End ?? "") + " ・ 追加予算 " + yen(total)) {
              ForEach(rows, id: \.ID) { d in
                Text(d.Category + "　" + yen(d.After) + " ・ " + (d.New?.label ?? ""))
                if let p = diff.Impact.Payments?.first(where: { $0.ID == d.ID }) {
                  Text("一括支払日　" + p.Date).font(.caption)
                }
              }
            }
          }
        } else {
          ForEach(diff.Differences, id: \.ID) { d in
            Text(d.Start + " 〜 " + d.End).font(.caption)
            if let hold = d.Hold, d.Delta != 0 {
              Text(d.Category + "　" + hold.previous + " → " + (hold.allocation ?? "残額を確保")).font(.headline)
              Text("総額 " + yen(d.Before) + " → " + yen(d.After))
              Text("使用済み " + yen(d.After - hold.Remaining) + "　残額 " + yen(hold.Remaining))
              Text("購入・引落の記録は変わりません。").font(.caption)
            } else if let hold = d.Hold, let allocation = hold.allocation {
              Text(d.Category + "　" + hold.previous + " → " + allocation).font(.headline)
              Text("配分する残額　" + yen(hold.Remaining))
              Text("予算額 " + yen(d.Before) + " と購入・引落の記録は変わりません。").font(.caption)
            } else if let hold = d.Hold {
              Text(d.Category + "　未配分 → 残額を確保").font(.headline)
              Text(hold.Date + " に確保　" + yen(hold.Remaining))
              Text("予算額 " + yen(d.Before) + " と支払日未定の扱いは変わりません。").font(.caption)
            } else if let row = d.New {
              Text(d.Category + "を追加 ・ " + row.label)
              Text("未設定 → " + yen(d.After)).font(.headline)
            } else {
              Text(d.Category + "　" + yen(d.Before) + " → " + yen(d.After)).font(.headline)
            }
            if d.Hold == nil { Text("差額 " + (d.Delta > 0 ? "+" : "") + yen(d.Delta)) }
            if let p = diff.Impact.Payments?.first(where: { $0.ID == d.ID }) {
              Text("一括支払日　" + p.Date + (p.Outside ? "（予測期間外のため対象外）" : ""))
            }
          }
        }
        Text("現行 → 変更案").font(.caption.bold())
        ForEach(diff.affected, id: \.Start) { period in
          if let after = diff.Proposed.Forecast.Periods.first(where: { $0.Start == period.Start }) {
            Text(period.End + " 残高").font(.caption)
            Text(
              diff.Current.Forecast.closing(period.End) + " → "
                + diff.Proposed.Forecast.closing(period.End))
            Text(
              "最初の不足日　" + (period.FirstGap.isEmpty ? "なし" : period.FirstGap) + " → "
                + (after.FirstGap.isEmpty ? "なし" : after.FirstGap))
            Text("最大不足額　" + yen(period.MaxGap) + " → " + yen(after.MaxGap))
          }
        }
        BudgetImpact(diff: diff, version: version, editPending: editPending)
        actions()
      }.font(.subheadline).frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

private struct ExpenseSchedules: View {
  let rows: [BudgetChat.Reply.ExpensePlan]
  let version: String
  let canOpen: Bool
  let open: (BudgetChat.TrialDraft) -> Void
  var body: some View {
    GroupBox("不足日と補填期限") {
      VStack(alignment: .leading, spacing: 10) {
        Text("残高と不足額は補填前です。追加手取りは前の不足を補った後に必要な差額です。")
        ForEach(rows, id: \.Amount) { row in
          DisclosureGroup(row.title + "　必要な手取り " + yen(row.Plan.Total)) {
            VStack(alignment: .leading, spacing: 8) {
              if canOpen, row.Amount > 0, let draft = row.Draft, draft.Version == version {
                Button(yen(row.Amount) + "の出金候補を確認") { open(draft) }.buttonStyle(.bordered)
              }
              Text("期間ごとの見通し").bold()
              FundingPeriods(plan: row.Plan)
              Text("入金期限と追加額").bold()
              Deadlines(plan: row.Plan)
              ForEach(row.Plan.DebitRisks ?? [], id: \.Date) { d in
                Text(d.Date + " は出金が先なら " + yen(d.Additional) + "不足")
              }
            }.padding(.vertical, 6)
          }
        }
        Text("日末残高を基準にしています。入金が出金より遅い場合は前日までにご用意ください。")
      }.font(.footnote).frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

struct FundingExclusions: View {
  let result: FundingPreview
  var editPending: ((String) -> Void)? = nil
  var body: some View {
    if result.UnknownFacts > 0 {
      VStack(alignment: .leading, spacing: 6) {
        Text("未確認の入出金　" + String(result.UnknownFacts) + "件").bold()
        Text(result.Unknown.summary)
        if result.Unknown.Undated > 0 {
          Text("うち日付未定 " + String(result.Unknown.Undated) + "件")
        }
        if let count = result.PendingCount, count > 0 {
          let label = result.IncludeAwaitingExpenses == true ? "変更後のみ計上 " : "変更後のみ別払い "
          Text(label + String(count) + "件 ・ 対象外 " + String(result.UnknownFacts - count) + "件")
        } else {
          Text("試算に含めていません。")
        }
        FactEvidence(version: result.Version, query: .init(Kind: "room_unknown", Start: "", End: "", Category: ""),
          separate: result.SeparatePendingCards == true, scope: result.PendingScope,
          expenses: result.IncludeAwaitingExpenses == true, through: result.Through, editPending: editPending)
          .id(result.Version).id(result.Through).id(result.PendingScope).id(result.SeparatePendingCards).id(result.IncludeAwaitingExpenses)
      }.font(.subheadline)
    }
    if result.CurrentUndated > 0 || result.ProposedUndated > 0 {
      Text("計算から除いた未配分予算　" + String(result.CurrentUndated) + "件 → " + String(result.ProposedUndated) + "件")
    }
  }
}

private struct FactEvidence: View {
  struct Request: Encodable {
    let Version: String
    let Through: String?
    let Query: BudgetChat.FactQuery
    let IncludeAwaitingExpenses: Bool
    let SeparatePendingCards: Bool
    let PendingScope: CardMonth?
  }
  struct Row: Decodable {
    let TrialDebit: Bool?
    let PendingKey: String?
    let Role, Category, Date, Confidence, Reason: String
    let Group: Int
    let Outside: Bool
    let Yen: Int?
    var label: String {
      let level = Confidence == "confirmed" ? "確定" : Confidence == "estimated" ? "見込み" : "未確認"
      let prefix = Group == 0 ? Role : "照合" + String(Group) + " ・ " + Role
      return [prefix, Date.isEmpty ? "日付未定" : Date, Category, Yen.map(yen) ?? "金額未確認", level]
        .joined(separator: "　")
    }
  }
  let version: String
  let query: BudgetChat.FactQuery
  var separate = false
  var scope: CardMonth? = nil
  var expenses = false
  var through: String? = nil
  @State private var rows: [Row]?
  @State private var busy = false
  @State private var warning = ""
  var editPending: ((String) -> Void)? = nil
  var body: some View {
    Button(rows == nil ? (query.Kind == "room_unknown" ? "未確認の内訳を見る" : "計算の内訳を見る") : "内訳を閉じる") {
      if rows != nil {
        rows = nil
      } else {
        busy = true
        Task { await load() }
      }
    }.disabled(busy)
    if busy { ProgressView() }
    if !warning.isEmpty { Text(warning).foregroundStyle(.red) }
    if let rows {
      if rows.isEmpty { Text("該当する入出金はありません。") }
      ForEach(rows.indices, id: \.self) { i in
        let row = rows[i]
        VStack(alignment: .leading) {
          Text(verbatim: row.label)
          if row.TrialDebit == true {
            Text(expenses ? "変更後のみ支出として計上" : "変更後のみ別払いとして計上").bold()
          } else {
            Text(verbatim: row.Reason.isEmpty ? "残高計算に含む" : "対象外 ・ " + row.Reason).bold()
          }
          if let key = row.PendingKey, !key.isEmpty, let editPending {
            Button(row.Category + "の予定を補う") { editPending(key) }.buttonStyle(.bordered)
          }
          if row.Outside { Text("照合相手は照会範囲外です。") }
        }.padding(.vertical, 4)
      }
    }
  }
  private func load() async {
    defer { busy = false }
    warning = ""
    do {
      let body = try JSONEncoder().encode(Request(Version: version, Through: through, Query: query, IncludeAwaitingExpenses: expenses, SeparatePendingCards: separate, PendingScope: scope))
      rows = try await API.request("consult/evidence", body: body)
    } catch let issue as API.Issue where issue.conflict {
      warning = "家計が更新されました。最新の記録で相談し直してください。"
    } catch { warning = "内訳を読み込めませんでした。もう一度お試しください。" }
  }
}

private struct DailyRates: View {
  let title: String
  let rates: [BudgetChat.DailyRate]
  var body: some View {
    VStack(alignment: .leading, spacing: 5) {
      Text(title).font(.caption.bold())
      ForEach(rates, id: \.Start) { rate in
        Text(rate.label).font(.caption).foregroundStyle(.secondary)
        Text("1日 " + yen(rate.Yen)).font(.headline).monospacedDigit()
      }
    }
  }
}

private struct SpendingRoomCard: View {
  let room: BudgetChat.Room
  let version: String
  var editPending: ((String) -> Void)? = nil
  var body: some View {
    GroupBox(room.Category + " ・ " + room.Start + " 〜 " + room.End) {
      VStack(alignment: .leading, spacing: 9) {
        if let sim = room.Simulation {
          Text("この上限に使った試算条件").bold()
          if sim.ExcludeEstimatedIncome { Text("見込み入金はすべて除外") }
          if let net = sim.TrialNet { Text(sim.AvailableFrom + " 副業手取り " + yen(net) + " を仮に加算") }
          if let held = sim.HeldTrial { Text(sim.AvailableFrom + " 副業手取り " + yen(held) + " は同日同額の入金と重なるため保留") }
          ForEach(sim.Moves ?? [], id: \.BudgetID) { move in
            Text((sim.MoveCategories?[move.BudgetID] ?? "カード") + " " + yen(move.Amount) + " を振替")
            Text(move.Payment + " 引落 " + yen(move.Amount + move.Fee) + "（手数料 " + yen(move.Fee) + " 込み）")
          }
          if sim.BeforeAvailable > 0 {
            Text("残りを使わなくても " + sim.AvailableFrom + " より前に " + yen(sim.BeforeAvailable) + " 不足")
          }
          Text("試算の入出金は予算を採用しても登録されません。").font(.footnote)
        }
        if let delays = room.Delays, !delays.isEmpty {
          Text("この上限に使った入金条件").bold()
          ForEach(delays.indices, id: \.self) { i in Text(delays[i].description) }
          Text("ほかの入金は予定どおりです。登録内容は変わりません。").font(.footnote)
        }
        if room.UnknownFacts > 0 {
          Text("試算に含めていない入出金　" + String(room.UnknownFacts) + "件").bold()
          Text(room.Unknown.summary)
          if room.Unknown.Undated > 0 { Text("うち日付未定 " + String(room.Unknown.Undated) + "件") }
          FactEvidence(version: version, query: .init(Kind: "room_unknown", Start: "", End: "", Category: ""), editPending: editPending).id(version)
          Divider()
        }
        if let rates = room.BudgetDaily {
          DailyRates(title: "予算を維持 ・ 残り" + yen(room.Remaining), rates: rates)
          if room.CurrentTotal > 0 {
            Text("予算を維持するには全期間で手取り" + yen(room.CurrentTotal) + (room.Delays == nil && room.Simulation == nil ? "が必要です（見込み入金を含む）。" : "が必要です（上記の入金条件）。")).font(.caption)
          }
          Divider()
        }
        if room.WithoutIncome != nil { Text("見込み入金を含む場合").bold() }
        if room.Feasible {
          Text("予算内であと使える額　" + yen(room.WithinBudget)).font(.headline)
          if let rates = room.WithinDaily { DailyRates(title: "予算内で使える日額", rates: rates) }
          Text("日末残高で見た上限　" + yen(room.Maximum))
          Text("上限を1円超えると " + room.Boundary + " に不足します。")
          if let risk = room.DebitRisk {
            Text("上限まで使い、出金が先なら " + risk.Date + " に一時的に" + yen(risk.Additional) + "不足します。")
              .foregroundStyle(.orange)
          }
        } else {
          Text("残りを使わなくても必要な手取り　" + yen(room.MinimumTotal)).font(.headline)
          DisclosureGroup("不足を補う期限") {
            ForEach(room.Deadlines ?? [], id: \.Date) { d in
              Text(d.Date + " までに追加 " + yen(d.Additional))
            }
          }
        }
        Text((room.Draft == true ? "未保存の案" : "現行予算") + "で必要な手取り　" + yen(room.CurrentTotal))
        if !room.CurrentDeadline.isEmpty { Text("最初の不足日　" + room.CurrentDeadline) }
        Divider()
        if let alt = room.WithoutIncome {
          Text("見込み入金を除いた場合").bold()
          if alt.Feasible {
            Text("予算内であと使える額　" + yen(alt.WithinBudget)).font(.headline)
            if let rates = alt.WithinDaily { DailyRates(title: "追加収入なしで予算内に収める場合", rates: rates) }
            Text("日末残高で見た上限　" + yen(alt.Maximum))
            Text("上限を1円超えると " + alt.Boundary + " に不足します。")
            if let risk = alt.DebitRisk {
              Text("出金が先なら " + risk.Date + " に一時的に" + yen(risk.Additional) + "不足します。")
                .foregroundStyle(.orange)
            }
          } else {
            Text("残りを使わなくても必要な手取り　" + yen(alt.MinimumTotal)).font(.headline)
            if let first = alt.Deadlines?.first {
              Text(first.Date + " までにまず" + yen(first.Additional) + "必要です。")
            }
          }
          Text((room.Draft == true ? "未保存の案" : "今の予算") + "で必要な手取り　" + yen(alt.CurrentTotal))
          Divider()
        }
        Text("予算 " + yen(room.Limit) + " ・ 利用済み " + yen(room.Spent))
        Text(
          (room.Mode == "daily" ? "日割り" : room.Mode == "hold" ? "残額をまとめて確保する想定" : room.Payment + " に一括") + "で計算。他の予算を維持して " + room.Through
            + " まで確認しました。")
        Text(
          "見込み入金 " + String(room.EstimatedIncomes) + "件。未配分の予算 " + String(room.UndatedBudgets) + "件は対象外です。"
            + (room.WithoutIncome != nil && room.UnknownFacts > 0 ? "未確認の入出金はどちらの試算にも含みません。" : "")
        ).font(.footnote).foregroundStyle(.secondary)
      }.frame(maxWidth: .infinity, alignment: .leading).font(.subheadline)
    }
  }
}

private struct BudgetExclusions: View {
  let unknown: UnknownBreakdown?
  let version: String
  let latest: String?
  var editPending: ((String) -> Void)? = nil
  var body: some View {
    if let u = unknown {
      let count = u.Income + u.Debit + u.Zero + u.MissingAmount
      if count > 0 {
        Text("残高に含めていない入出金　" + String(count) + "件").bold()
        Text(u.summary)
        if u.Undated > 0 { Text("うち日付未定 " + String(u.Undated) + "件") }
        if latest == version {
          FactEvidence(version: version, query: .init(Kind: "room_unknown", Start: "", End: "", Category: ""), editPending: editPending).id(version)
        } else if latest != nil {
          Text("家計が更新されたため、当時の件数だけを表示しています。").font(.caption)
        }
      }
    } else {
      Text("この記録には未確認の入出金の件数がありません。").font(.caption)
    }
  }
}

private struct BudgetImpact: View {
  let diff: BudgetChat.Comparison
  let version: String?
  var editPending: ((String) -> Void)? = nil
  var body: some View {
    let impact = diff.Impact
    Divider()
    Text(impact.Through + " までに必要な追加手取り").bold()
    Text(yen(impact.Current.Total) + " → " + yen(impact.Proposed.Total)).font(.headline)
    if diff.Daily != nil {
      let change = impact.Proposed.Total - impact.Current.Total
      Text(
        change == 0
          ? "必要な手取りは変わりません" : "必要な手取りは" + yen(abs(change)) + (change > 0 ? "増えます" : "減ります"))
    }
    Text("最初の期限　" + impact.Current.deadline + " → " + impact.Proposed.deadline)
    Text("見込み入金 " + String(impact.EstimatedIncomes) + "件を含みます。補填前の日末残高で計算しています。").font(.caption)
    if let change = impact.FirstIncrease { Text(change.summary("現行")).bold() }
    if let alt = impact.WithoutIncome {
      Text("見込み入金がすべて入らない場合").bold()
      Text("追加手取り（現行 → 変更案）")
      Text(yen(alt.Current.Total) + " → " + yen(alt.Proposed.Total)).font(.headline)
      Text("最初の期限　" + alt.Current.deadline + " → " + alt.Proposed.deadline)
      if let change = impact.FirstIncreaseWithoutIncome { Text(change.summary("現行")).bold() }
    }
    BudgetExclusions(unknown: impact.Unknown, version: diff.Version, latest: version, editPending: editPending)
    if !(diff.Proposed.Undated ?? [:]).isEmpty || !(diff.Current.Undated ?? [:]).isEmpty {
      Text("日末残高に含めない未配分予算　" + String(diff.Current.Undated?.count ?? 0) + "件 → " + String(diff.Proposed.Undated?.count ?? 0) + "件")
    }
    DisclosureGroup("全期間の残高と補填期限") {
      ForEach(diff.Current.Forecast.Periods, id: \.Start) { p in
        if let q = diff.Proposed.Forecast.Periods.first(where: { $0.Start == p.Start }) {
          VStack(alignment: .leading, spacing: 5) {
            Text(p.Start + " 〜 " + p.End).bold()
            Text(
              "期末残高　" + diff.Current.Forecast.closing(p.End) + " → "
                + diff.Proposed.Forecast.closing(p.End))
            Text("追加手取り　" + yen(p.Additional) + " → " + yen(q.Additional))
            dues("現行", diff.Current.Forecast, p)
            dues("変更案", diff.Proposed.Forecast, q)
          }.frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, 5)
        }
      }
    }
  }
  @ViewBuilder private func dues(
    _ label: String, _ timeline: BudgetChat.Timeline, _ period: BudgetChat.Period
  ) -> some View {
    if period.MaxGap > 0 { Text(label + "の最大不足　" + period.WorstDate + " に" + yen(period.MaxGap)) }
    ForEach(
      timeline.Days.filter {
        $0.Date >= period.Start && $0.Date <= period.End && $0.Additional > 0
      }, id: \.Date
    ) { d in
      Text(label + "　" + d.Date + " までに追加 " + yen(d.Additional))
      if let total = d.Cumulative { Text(label + "の累計　" + yen(total)).font(.caption) }
    }
  }
}

private struct BudgetReceipt: View {
  let saved: BudgetChat.Saved
  let version: String?
  var editPending: ((String) -> Void)? = nil
  var body: some View {
    let timeline = saved.Current.Forecast
    GroupBox("予算反映時点の見通し") {
      VStack(alignment: .leading, spacing: 8) {
        BudgetGapNotice(gaps: saved.BudgetGaps)
        if let version, version != saved.Version {
          Text("反映後に家計が更新されています。最新の残高は資金繰りで確認してください。").foregroundStyle(.orange)
        }
        if let last = timeline.Periods.last {
          Text(last.End + " までの追加手取り　" + yen(saved.Coverage.Total)).bold()
          Text("最初の補填期限　" + saved.Coverage.deadline)
          Text(last.End + " の残高見込み　" + timeline.closing(last.End))
        }
        if let count = saved.EstimatedIncomes {
          Text("見込み入金 " + String(count) + "件を含む、補填前の残高です。").font(.caption)
        }
        if let alt = saved.WithoutIncome {
          Text("見込み入金を除いた必要手取り　" + yen(alt.Total)).bold()
          Text("除外時の最初の期限　" + alt.deadline)
        }
        BudgetExclusions(unknown: saved.Unknown, version: saved.Version, latest: version, editPending: editPending)
        if !(saved.Current.Undated ?? [:]).isEmpty { Text("未配分の予算は対象外です。") }
        ForEach((saved.Payments ?? []).filter { $0.Outside }, id: \.ID) { p in
          Text(p.Date + " の一括払いは予測期間外です。")
        }
        DisclosureGroup("反映後の期末残高と補填期限") {
          ForEach(timeline.Periods, id: \.Start) { p in
            VStack(alignment: .leading, spacing: 4) {
              Text(p.End + "　" + timeline.closing(p.End)).bold()
              ForEach(
                timeline.Days.filter {
                  $0.Date >= p.Start && $0.Date <= p.End && $0.Additional > 0
                }, id: \.Date
              ) { d in
                Text(d.Date + " までに追加 " + yen(d.Additional))
                if let total = d.Cumulative { Text("累計　" + yen(total)).font(.caption) }
              }
            }.frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, 4)
          }
        }
      }.font(.subheadline).frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

private struct BudgetPairCard: View {
  let pair: BudgetChat.BudgetPair
  var body: some View {
    GroupBox(pair.Category + "の予算比較") {
      VStack(alignment: .leading, spacing: 10) {
        if !pair.Missing.isEmpty { Text(pair.Missing) }
        if let a = pair.Current {
          Grid(alignment: .trailing, horizontalSpacing: 8, verticalSpacing: 8) {
            GridRow {
              Text("項目")
              Text("今月")
              Text("翌月")
              Text("差額")
            }.foregroundStyle(.secondary)
            row("予算", a.Limit, pair.Next?.Limit, pair.Delta?.Limit)
            row("実績", a.Spent, pair.Next?.Spent, pair.Delta?.Spent)
            row("予算残", a.Remaining, pair.Next?.Remaining, pair.Delta?.Remaining).bold()
          }.monospacedDigit().font(.footnote).frame(maxWidth: .infinity)
          Text("差額は翌月から今月を引いた額です。実績は利用日で集計した記録済みの金額です。予算残は口座残高と異なります。").font(.caption)
          DisclosureGroup("利用期間と方針") {
            period("今月", a)
            if let b = pair.Next { period("翌月", b) }
          }.font(.footnote)
        }
      }.frame(maxWidth: .infinity, alignment: .leading)
    }
  }
  private func row(_ title: String, _ a: Int, _ b: Int?, _ diff: Int?) -> some View {
    GridRow {
      Text(title).gridColumnAlignment(.leading)
      Text(yen(a))
      Text(b.map(yen) ?? "—")
      Text(diff.map { ($0 > 0 ? "+" : "") + yen($0) } ?? "—")
    }
  }
  private func period(_ title: String, _ p: BudgetChat.BudgetPair.Period) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(title + "　" + p.Start + "〜" + p.End).bold()
      ForEach(p.Policies, id: \.Start) { w in Text(verbatim: w.label) }
    }.frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, 5)
  }
}

private struct FundingDatePicker: View {
  let result: FundingPreview
  let apply: (String) -> Void
  @State private var chosen: Date?
  @State private var net = ""
  var body: some View {
    if let start = TransferDraft.date(result.Current.Periods.first?.Start ?? ""),
      let end = TransferDraft.date(result.AvailableUntil ?? result.Current.Periods.last?.End ?? ""), start <= end
    {
      let fallback = TransferDraft.date(result.AvailableFrom) ?? start
      let day = stamp(chosen ?? fallback)
      VStack(alignment: .leading, spacing: 8) {
        DatePicker(
          "副業の最短入金日", selection: Binding(get: { chosen ?? fallback }, set: { chosen = $0 }),
          in: start...end, displayedComponents: .date)
        Button("この日で比較") { apply("副業の最短入金日は" + day) }.buttonStyle(.bordered).disabled(
          day == result.AvailableFrom)
        TextField("仮の副業手取り（円・1回分）", text: $net).keyboardType(.numberPad).textFieldStyle(
          .roundedBorder)
        Button("この日に入金して比較") { apply(day + "に副業手取り" + net + "円") }
          .buttonStyle(.bordered).disabled(
            net.range(of: "^[1-9][0-9]{0,8}$", options: .regularExpression) == nil)
        if result.HeldTrial != nil {
          Button("別の収入として再試算") { apply("別の収入として再試算") }.buttonStyle(.bordered)
        }
        if result.TrialNet != nil || result.HeldTrial != nil {
          Button("仮の副業入金を解除") { apply("仮の副業入金を解除") }.buttonStyle(.bordered)
        }
        Text("当日の支払いに間に合うと仮定します。入金は登録しません。").font(.caption)
      }
    }
  }
}

private struct SpendingCard: View {
  let row: BudgetChat.Spending
  var body: some View {
    GroupBox(row.Category.isEmpty ? "全費目" : row.Category) {
      VStack(alignment: .leading, spacing: 8) {
        Text(row.Start + " 〜 " + row.End).font(.footnote)
        if row.Count == 0 && row.DueCount == 0 {
          Text("該当する購入・引落の記録はありません。")
        } else {
          LabeledContent("購入実績（" + String(row.Count) + "件）", value: yen(row.Purchases)).bold()
          LabeledContent("うちカード利用", value: yen(row.Used))
          LabeledContent("そのうち期間後に引落", value: yen(row.Later)).font(.footnote)
          Divider()
          LabeledContent("カード引落", value: yen(row.Due)).bold()
          LabeledContent("うち期間前の利用", value: yen(row.Earlier))
          LabeledContent("うち見込み", value: yen(row.EstimatedDue))
          Text("引落は登録した購入分のみです。期間前の利用と見込みは重なる場合があります。").font(.caption)
        }
        if let m = row.Mix {
          Divider()
          if row.Count > 0 {
            Text("購入実績の内訳（カード以外）").bold()
            LabeledContent("即時払い", value: yen(m.Debit))
            LabeledContent("チャージ残高で購入", value: yen(m.Charge))
            LabeledContent("ATMの現金で購入", value: yen(m.ATM))
            if m.Prior > 0 {
              Text("うち期間前に移した分 " + yen(m.Prior))
              Text("この分は口座から再度差し引きません。").font(.caption)
            }
          }
          if let t = m.Transfers {
            Text("対応する期間内の資金移動（" + String(t.Count) + "件）").bold()
            if t.Charge > 0 {
              LabeledContent("チャージ", value: yen(t.Charge))
              if let used = t.ChargeAssigned, let gap = t.ChargeUnmatched {
                Text("範囲内の購入 " + yen(used) + "　差額 " + yen(gap)).font(.subheadline)
              }
            }
            if t.ATM > 0 {
              LabeledContent("ATM出金", value: yen(t.ATM))
              if let used = t.ATMAssigned, let gap = t.ATMUnmatched {
                Text("範囲内の購入 " + yen(used) + "　差額 " + yen(gap)).font(.subheadline)
              }
            }
            Text("照会範囲外の利用もあり得るため、差額から手元の残高は分かりません。").font(.caption)
            LabeledContent("基準日前・残高反映済み", value: yen(t.Excluded))
            Text("口座から差し引く分 " + yen(t.Charge + t.ATM - t.Excluded))
            LabeledContent("うち見込み", value: yen(t.Estimated))
            if let later = t.Later, later > 0 {
              Text("この期間に移したうち、後の期間に使った分 " + yen(later))
              Text("照会範囲内で確認できた購入分です。").font(.caption)
            }
            Text("購入に使った資金移動を各1回集計します。購入実績には加えません。").font(.caption)
          } else if !row.Category.isEmpty {
            Text("費目別の表示では資金移動の総額を省いています。").font(.caption)
          }
          if let b = m.Budget {
            LabeledContent("予算", value: yen(b.Limit))
            LabeledContent("使用済み", value: yen(b.Spent))
            Text("予算残 " + yen(b.Remaining)).bold()
            if b.Spent != row.Purchases {
              Text("予算の使用済み額と登録済みの購入実績に差があります。").font(.caption)
            }
          }
        }
      }.frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

private struct ChatBudgetChecks: View {
  let checks: [BudgetChat.BudgetCheck]
  var body: some View {
    GroupBox {
      VStack(alignment: .leading, spacing: 8) {
        Label("予算の設定状況", systemImage: "calendar").font(.headline)
        Text("未設定分の支出は計算に含みません。未設定区間が残る場合、使える額と必要な手取りは暫定です。")
          .font(.footnote)
        ForEach(checks.indices, id: \.self) { index in
          let check = checks[index]
          if let gaps = check.Gaps, !gaps.isEmpty {
            DisclosureGroup(check.label) {
              ForEach(gaps, id: \.self) { gap in
                Text((gap.Category.isEmpty ? "全費目" : gap.Category) + "　" + gap.Start + " 〜 " + gap.End)
                  .font(.footnote).frame(maxWidth: .infinity, alignment: .leading)
              }
            }
          } else {
            Text(check.label).font(.subheadline)
          }
        }
      }.frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

private struct FactWindowView: View {
  let window: BudgetChat.FactWindow
  var body: some View {
    VStack(alignment: .leading, spacing: 5) {
      if let warning = window.Warning {
        Label(warning, systemImage: "exclamationmark.circle").font(.subheadline.bold())
      }
      DisclosureGroup(window.title) {
        VStack(alignment: .leading, spacing: 6) {
          Text(window.income)
          Text(window.expense)
          Text("回答時点の登録分です。生活費の予算と仮の変更は含みません。")
          if let rows = window.Periods, rows.count > 1 {
            DisclosureGroup(window.periodTitle) {
              ForEach(rows, id: \.Start) { row in
                VStack(alignment: .leading, spacing: 3) {
                  Divider()
                  Text(row.Start + " 〜 " + row.End).bold()
                  if let missing = row.Missing { Text(missing).bold().foregroundStyle(.orange) }
                  Text(row.income)
                  Text(row.expense)
                }.frame(maxWidth: .infinity, alignment: .leading)
              }
            }.accessibilityIdentifier("factPeriods")
          }
        }.frame(maxWidth: .infinity, alignment: .leading)
      }.font(.footnote)
    }
  }
}
