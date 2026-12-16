import SwiftUI

private struct WeekConditions: View {
  @Binding var policy: WeekPolicy

  var body: some View {
    Stepper("週\(policy.Limit)回まで", value: $policy.Limit, in: 0...7)
    Picker("土日の午前", selection: $policy.Window) {
      Text("指定なし").tag("any")
      Text("空ける").tag("avoid")
      Text("この時間だけ使う").tag("only")
    }
    TextField("終了日（YYYY-MM-DD）", text: $policy.Through)
    Text("開始日 " + policy.From + "。終了日の空欄は継続を意味します。").font(.footnote)
  }
}

struct WeekChoiceScreen: View {
  @State private var input: WeekActivity
  @State private var duration = "30"
  @State private var free = "0"
  @State private var morning = "0"
  @State private var cost = "0"
  @State private var past: [WeekDecision] = []
  @State private var saved: WeekOptions?
  @State private var proposal: WeekOptions?
  @State private var policy: WeekPolicy
  @State private var correction: WeekPolicy?
  @State private var categories: [String] = []
  @State private var count = 0
  @State private var share = false
  @State private var busy = false
  @State private var message = ""
  @FocusState private var typing: Bool

  init(start: String) {
    _input = State(initialValue: WeekActivity(Start: start))
    _policy = State(initialValue: WeekPolicy(Reason: "", From: start))
  }

  var body: some View {
    Form {
      Section(input.Start + " からの7日間") {
        TextField("活動名", text: $input.Title).focused($typing).accessibilityIdentifier("activityTitle")
        Stepper("希望 \(input.Desired)回（確定分を含む）", value: $input.Desired, in: 1...7)
        minutes("1回の所要時間", $duration)
        minutes("予定を除く空き時間", $free)
        minutes("うち土日の午前", $morning)
        LabeledContent("1回の費用（円）") {
          TextField("無料なら0", text: $cost)
            .keyboardType(.numberPad).multilineTextAlignment(.trailing).focused($typing)
        }
        if let amount = Int(cost), amount > 0 {
          Picker("費目", selection: $input.Category) {
            Text("選択してください").tag("")
            ForEach(categories, id: \.self) { Text($0).tag($0) }
          }
          if categories.isEmpty { Text("対象週の予算を確認してください。") }
        }
        Text("外部カレンダーは未接続です。予定やタスクは登録しません。").font(.footnote)
        if let date = diaryDate(input.Start) {
          NavigationLink("活動の優先期間・休止") {
            ActivityPreferenceScreen(date: date, title: input.Title) {
              proposal = nil
              message = ""
            }
          }
        }
        Button("翌週の案を作る") { Task { await propose() } }
          .disabled(activity == nil)
        Button("履歴と方針を読み直す") { Task { await refresh() } }
      }
      if !message.isEmpty { Text(message).accessibilityIdentifier("weekStatus") }
      if busy { ProgressView() }
      if let proposal, let advice = proposal.Advice, advice.Input == activity {
        suggestion(proposal, advice)
      }
      if let saved, let rule = Binding($correction) {
        Section(input.Title + "の保存済み方針") {
          TextField("方針の理由", text: rule.Reason).focused($typing)
          WeekConditions(policy: rule)
          Button("方針を訂正") {
            let value = rule.wrappedValue
            Task { await record { try await saved.correct(input, rule: value) } }
          }.disabled(rule.wrappedValue.Reason.isEmpty || rule.wrappedValue == saved.Rule)
        }
      }
      Section("この週の判断履歴") {
        ForEach(past.indices.reversed(), id: \.self) { index in
          let item = past[index]
          VStack(alignment: .leading) {
            Text(item.Advice.Input.Title + " ・ " + (item.Count == 0 ? "見送り" : "追加\(item.Count)回を採用"))
            Text((item.Reason.isEmpty ? "理由なし" : item.Reason) + (item.Shared == nil ? "（今回のみ）" : "（方針に指定）"))
              .foregroundStyle(.secondary)
          }
          if let saved, item.Count > 0,
             index == past.lastIndex(where: { $0.Advice.Input.Title == item.Advice.Input.Title }),
             let first = diaryDate(item.Advice.Input.Start), let last = diaryDate(item.Advice.End), first <= last {
            NavigationLink("1日分を試算") {
              DayTrialScreen(choice: item, revision: saved.Revision, range: first...last)
            }
          }
        }
      }
    }
    .disabled(busy)
    .navigationTitle("翌週を考える")
    .toolbar { if typing { Button("入力完了") { typing = false } } }
    .task { await refresh() }
    .onChange(of: input) { before, after in
      proposal = nil
      message = ""
      if before.Title != after.Title { correction = nil }
    }
    .onChange(of: [duration, free, morning, cost]) {
      proposal = nil
      message = ""
    }
  }

  private var activity: WeekActivity? {
    guard !input.Title.isEmpty, let minutes = Int(duration), let total = Int(free),
          let weekend = Int(morning), let amount = Int(cost), minutes > 0, total >= 0,
          weekend >= 0, weekend <= total, amount >= 0, amount == 0 || !input.Category.isEmpty else { return nil }
    var value = input
    value.Minutes = minutes
    value.Free = total
    value.WeekendMorning = weekend
    value.Cost = amount
    if amount == 0 { value.Category = "" }
    return value
  }

  private func minutes(_ label: String, _ value: Binding<String>) -> some View {
    LabeledContent(label + "（分）") {
      TextField(label, text: value)
        .multilineTextAlignment(.trailing).keyboardType(.numberPad).focused($typing).accessibilityIdentifier(label)
    }
  }

  private func suggestion(_ source: WeekOptions, _ a: WeekSuggestion) -> some View {
    Section(a.Suggested == 0 ? "追加の提案なし" : "追加で\(a.Suggested)回") {
      Text("同じ活動の確定分 \(a.Existing)件、その他 \(a.Other)件。休止 \(a.Paused)日、使える時間 \(a.Available)分。")
      if let rule = a.Rule {
        Text("方針　" + rule.Reason + "（週\(rule.Limit)回まで）")
        Text(rule.Window == "only" ? "土日の午前のみ" : rule.Window == "avoid" ? "土日の午前を空ける" : "時間帯の指定なし")
      }
      if let amount = a.Remaining { Text(input.Category + "の残り \(amount)円。期間をまたぐ場合は少ない残額を使います。") }
      if !a.Missing.isEmpty { Text(a.Missing) }
      if a.Maximum == 0 && a.Missing.isEmpty { Text("空き時間、休止期間、回数の上限や予算を確認してください。") }
      if a.Maximum > 0 {
        Stepper("追加 \(count)回（上限\(a.Maximum)回）", value: $count, in: 0...a.Maximum)
      }
      TextField("選んだ理由（任意）", text: $policy.Reason).focused($typing)
      Toggle("理由と条件を今後の方針にする", isOn: $share)
      if share {
        Text("同じ活動の方針を置き換えます。理由を入力してください。")
        WeekConditions(policy: $policy)
      }
      Group {
        if count > 0 {
          Button(count == a.Suggested ? "採用する" : "修正して採用") {
            choose(source, count == a.Suggested ? .accept : .edit)
          }
        }
        Button("見送る") { choose(source, .skip) }
      }.disabled(share && policy.Reason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
    }
  }

  private func choose(_ source: WeekOptions, _ action: WeekOptions.Decision) {
    Task {
      await record {
        try await source.decide(action, count: action == .skip ? 0 : count, reason: policy.Reason, shared: share ? policy : nil)
      }
    }
  }

  private func reload() async throws {
    let history = try await WeekOptions.read(.choices, input)
    past = history.Past ?? []
    saved = history
    correction = history.Rule
  }

  private func refresh() async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    message = ""
    proposal = nil
    do {
      try await reload()
      categories = try await WeekOptions.read(.categories, input).Categories ?? []
    } catch { message = error.localizedDescription }
  }

  private func propose() async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    typing = false
    message = ""
    proposal = nil
    do {
      guard let activity else { return }
      let view = try await WeekOptions.read(.propose, activity)
      guard let advice = view.Advice, advice.Input == activity else { throw API.Issue("入力内容を確認してください。") }
      count = advice.Suggested
      share = false
      policy = WeekPolicy(Reason: "", From: input.Start, Limit: input.Desired)
      proposal = view
    } catch { message = error.localizedDescription }
  }

  private func record(_ save: () async throws -> Void) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    typing = false
    proposal = nil
    correction = nil
    saved = nil
    past = []
    do {
      try await save()
      message = "保存しました。予定やタスクは登録していません。"
    } catch let issue as API.Issue {
      message = issue.conflict ? "根拠が変わったため未反映です。もう一度案を作ってください。" : issue.localizedDescription
    } catch {
      message = "保存結果が不明です。履歴を確認してください。"
    }
    do { try await reload() }
    catch { message += " 履歴と方針を読み直してください。" }
  }
}
