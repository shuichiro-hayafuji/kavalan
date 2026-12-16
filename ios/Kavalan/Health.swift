import SwiftUI

private struct Goal: Codable {
  let HeightMM, Target, Burn, Aim, Low, High: Int
  let Mode: String
}
private struct HealthWeek: Decodable {
  struct Day: Decodable {
    let Date: String
    let Grams, Kcal, Target, Burn: Int
    let Known, Partial: Bool
    let Entries: Int
    let Missing, SkippedSlots, UnknownSlots: [String]?
    var intake: String {
      if Entries == 0 { return "未記録" }
      if !Known { return "kcal不明" }
      if Entries == SkippedSlots?.count { return "欠食のみ" }
      return String(Kcal) + " kcal" + (Partial ? "＊" : "")
    }
  }
  struct Finding: Decodable {
    let Label: String
    let Kcal, Count: Int
    let Share: Double
  }
  struct Totals: Decodable {
    let Kcal, Recorded, MealDays, Days, ComparedKcal, Target, Burn, VsBurn, VsTarget: Int
  }
  struct Trend: Decodable {
    let Next, Reason, Arrival: String
    let NextGrams, Samples: Int
  }
  let Date, Start, End, Effective, Range: String
  let Goal: Goal
  let Days: [Day]
  let Summary: Totals
  let Pace: Trend
  let Revision, Count, Average: Int
  let Meals, Foods: [Finding]?
}
private func kg(_ grams: Int) -> String {
  grams == 0 ? "未測定" : String(Double(grams) / 1000) + " kg"
}
private func delta(_ value: Int) -> String { (value > 0 ? "+" : "") + String(value) + " kcal" }
struct HealthScreen: View {
  @Environment(\.dismiss) private var dismiss
  @State private var date: Date
  @State private var week: HealthWeek?
  @State private var error = ""
  @State private var edit = false
  private let openDay: (Date) -> Void

  init(date: Date, openDay: @escaping (Date) -> Void) {
    _date = State(initialValue: date)
    self.openDay = openDay
  }

  private var navigation: some View {
    HStack {
      let previous = adjacentWeek(date, offset: -1)
      let next = adjacentWeek(date, offset: 1)
      Button("前週") { if let previous { date = previous } }.disabled(previous == nil)
      Spacer()
      DatePicker("基準日", selection: $date, displayedComponents: .date).labelsHidden()
      Spacer()
      Button("翌週") { if let next { date = next } }.disabled(next == nil)
    }.buttonStyle(.borderless)
  }

  var body: some View {
    NavigationStack {
      List {
        navigation
        if let h = week, h.Date == stamp(date) {
          overview(h)
          Section("体重と摂取量") {
            ForEach(h.Days, id: \.Date) { d in
              DisclosureGroup {
                if let missing = d.Missing { Text("未記録　" + missing.joined(separator: "・")) }
                if let skipped = d.SkippedSlots { Text("欠食　" + skipped.joined(separator: "・") + "（0 kcal）") }
                if let unknown = d.UnknownSlots { Text("kcal不明　" + unknown.joined(separator: "・")) }
                if d.Target > 0 {
                  Text("推定消費 " + String(d.Burn) + " ／ 目標 " + String(d.Target) + " kcal")
                  if d.Known && !d.Partial {
                    LabeledContent("消費との差", value: delta(d.Kcal - d.Burn))
                    LabeledContent("目標との差", value: delta(d.Kcal - d.Target))
                  }
                } else {
                  Text("目標未設定")
                }
                if let selected = diaryDate(d.Date) {
                  Button(d.Date + " の記録へ") {
                    openDay(selected)
                    dismiss()
                  }
                }
              } label: {
                HStack {
                  Text(String(d.Date.suffix(5)))
                  Spacer()
                  Text(kg(d.Grams))
                  Spacer()
                  Text(d.intake)
                }
                .font(.subheadline).monospacedDigit()
              }
            }
            Text("＊は記録した分のみ").font(.footnote)
          }
          balance(h)
          trend(h.Pace)
          ranking("摂取量が多かった食事", h.Meals)
          ranking("繰り返し摂った食品・飲み物", h.Foods)
        } else if error.isEmpty {
          ProgressView()
        } else {
          Text(error)
          Button("再読み込み") { Task { await load() } }
        }
      }.navigationTitle("週の振り返り").navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .topBarLeading) {
            NavigationLink("週のまとめ") { WeekScreen(date: stamp(date)).id(stamp(date)) }
          }
          ToolbarItem(placement: .topBarTrailing) { Button("閉じる") { dismiss() } }
        }
        .task(id: stamp(date)) { await load() }
        .sheet(isPresented: $edit, onDismiss: { Task { await load() } }) {
          if let h = week { GoalScreen(h: h) }
        }
    }
  }
  func load() async {
    let key = stamp(date)
    error = ""
    do {
      let value: HealthWeek = try await API.request("health?date=" + key)
      if stamp(date) == key && !Task.isCancelled { week = value }
    } catch {
      if stamp(date) == key && !Task.isCancelled {
        week = nil
        self.error = "記録を取得できませんでした。"
      }
    }
  }
  @ViewBuilder private func overview(_ h: HealthWeek) -> some View {
    Section(h.Start + " 〜 " + h.End) {
      LabeledContent("平均体重 ・ " + String(h.Count) + "日", value: kg(h.Average))
      if !h.Range.isEmpty { Text(h.Range) }
      let s = h.Summary
      Text("食事の記録 " + String(s.MealDays) + "日 ・ 集計 " + String(s.Recorded) + "日")
      LabeledContent("摂取量", value: s.Recorded > 0 ? String(s.Kcal) + " kcal" : (s.MealDays > 0 ? "kcal不明" : "未記録"))
      if h.Summary.Recorded > 0 && h.Days.contains(where: { $0.Partial }) {
        Text("記録した分のみ").font(.footnote)
      }
    }
  }
  @ViewBuilder private func balance(_ h: HealthWeek) -> some View {
    let s = h.Summary
    let g = h.Goal
    Section("カロリー収支 ・ " + String(s.Days) + "日分") {
      if s.Days > 0 {
        Text(
          "摂取 " + String(s.ComparedKcal) + " ／ 消費 " + String(s.Burn) + " ／ 目標 " + String(s.Target)
            + " kcal")
        LabeledContent("消費との差", value: delta(s.VsBurn))
        LabeledContent("目標との差", value: delta(s.VsTarget))
      }
      Text("目標があり、食事の記録がそろった日だけで比較します。").font(.footnote)
      if !h.Effective.isEmpty {
        Text(h.Effective + " から")
        Text(g.Mode == "loss" ? "減量中 ・ 目標 " + kg(g.Aim) : "維持期 ・ " + kg(g.Low) + " 〜 " + kg(g.High))
        Text("推定消費 " + String(g.Burn) + " ／ 摂取目標 " + String(g.Target) + " kcal")
      }
      Button(h.Effective.isEmpty ? "目標を設定" : "目標を変更") { edit = true }
    }
  }
  @ViewBuilder private func trend(_ p: HealthWeek.Trend) -> some View {
    Section("今のペースが続いたら") {
      Text("直近28日で" + String(p.Samples) + "回測定。直近の体重からの目安です。")
      if !p.Next.isEmpty { Text(p.Next + " 頃に約 " + kg((p.NextGrams + 50) / 100 * 100)) }
      if !p.Arrival.isEmpty { Text("目標到達の目安　" + p.Arrival) }
      if !p.Reason.isEmpty { Text(p.Reason) }
    }
  }
  @ViewBuilder private func ranking(_ title: String, _ rows: [HealthWeek.Finding]?) -> some View {
    Section(title) {
      if let rows, !rows.isEmpty {
        Text("記録した週の摂取量に対する割合です。").font(.footnote)
        ForEach(rows, id: \.Label) { f in
          Text(f.Label + (f.Count > 1 ? " ・ " + String(f.Count) + "食" : ""))
          LabeledContent(String(f.Kcal) + " kcal", value: String(f.Share) + "%")
        }
      } else {
        Text("該当する記録がありません。")
      }
    }
  }
}

private struct GoalScreen: View {
  struct Input: Encodable {
    let Date, Mode: String
    let Revision, HeightMM: Int
  }
  struct Proposal: Decodable {
    let Date: String
    let Grams, Burn, Target: Int
  }
  struct Save: Encodable {
    let Date, OperationID: String
    let Revision: Int
    let Goal: Goal
  }
  @Environment(\.dismiss) private var dismiss
  let h: HealthWeek
  @State private var mode = "maintain"
  @State private var height = ""
  @State private var aim = ""
  @State private var low = ""
  @State private var high = ""
  @State private var burn = ""
  @State private var target = ""
  @State private var proposal: Proposal?
  @State private var busy = false
  @State private var message = ""
  @FocusState private var activeField: String?
  @State private var pending: Save?
  func scaled(_ s: String, _ factor: Int) -> Int {
    let normalized = s.replacingOccurrences(of: ",", with: ".")
    guard normalized.wholeMatch(of: /[0-9]{1,5}(\.[0-9]{1,3})?/) != nil, let v = Double(normalized)
    else { return 0 }
    let n = v * Double(factor)
    return abs(n - n.rounded()) < 0.000001 ? Int(n.rounded()) : 0
  }
  var goal: Goal {
    Goal(
      HeightMM: scaled(height, 10), Target: scaled(target, 1), Burn: scaled(burn, 1),
      Aim: mode == "loss" ? scaled(aim, 1000) : 0, Low: mode == "maintain" ? scaled(low, 1000) : 0,
      High: mode == "maintain" ? scaled(high, 1000) : 0, Mode: mode)
  }
  var valid: Bool {
    let g = goal
    return g.HeightMM > 0 && g.Target > 0 && g.Burn > 0
      && (mode == "loss" ? g.Aim > 0 : g.Low > 0 && g.High >= g.Low)
  }
  var body: some View {
    NavigationStack {
      Form {
        Section(h.Date + " から次の変更日まで") {
          Picker("管理方法", selection: $mode) {
            Text("維持期").tag("maintain")
            Text("減量中").tag("loss")
          }.pickerStyle(.segmented)
          if mode == "loss" {
            field("目標体重（kg）", $aim)
          } else {
            field("下限（kg）", $low)
            field("上限（kg）", $high)
          }
          field("身長（cm）", $height)
          Button("摂取量の目安を試算") { Task { await estimate() } }.disabled(goal.HeightMM == 0)
          Text("架空の成人用です。身長と直近7日の体重から体表面積を求め、活動量を仮定します。実際の食事管理には使用できません。").font(.footnote)
          if let p = proposal {
            Text(p.Date + " の " + kg(p.Grams) + " で試算")
            Text("消費 " + String(p.Burn) + " ／ 摂取 " + String(p.Target) + " kcal")
            Button("目安を入力欄に反映") {
              burn = String(p.Burn)
              target = String(p.Target)
            }
          }
          field("推定消費量（kcal/日）", $burn)
          field("摂取目標（kcal/日）", $target)
        }.disabled(busy || pending != nil)
        if !message.isEmpty { Text(message).foregroundStyle(.red) }
        Button(pending == nil ? "目標を確定" : "保存結果を確認") { Task { await save() } }.disabled(
          busy || !valid)
      }.navigationTitle("目標の設定").navigationBarTitleDisplayMode(.inline)
        .scrollDismissesKeyboard(.interactively)
        .interactiveDismissDisabled(busy || pending != nil)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) {
            Button("キャンセル") { dismiss() }.disabled(busy || pending != nil)
          }
          ToolbarItem(placement: .confirmationAction) {
            if activeField != nil { Button("入力完了") { activeField = nil } }
          }
        }
        .onChange(of: height) { _, _ in proposal = nil }
        .onChange(of: mode) { _, _ in proposal = nil }
        .onAppear {
          let g = h.Goal
          if !h.Effective.isEmpty {
            mode = g.Mode
            height = String(Double(g.HeightMM) / 10)
            burn = String(g.Burn)
            target = String(g.Target)
            if g.Aim > 0 { aim = String(Double(g.Aim) / 1000) }
            if g.Low > 0 {
              low = String(Double(g.Low) / 1000)
              high = String(Double(g.High) / 1000)
            }
          }
        }
    }
  }
  func field(_ name: String, _ value: Binding<String>) -> some View {
    VStack(alignment: .leading) {
      Text(name).font(.caption).foregroundStyle(.secondary)
      TextField(name, text: value).focused($activeField, equals: name).keyboardType(.decimalPad)
        .accessibilityIdentifier(name)
    }
  }
  func estimate() async {
    busy = true
    defer { busy = false }
    message = ""
    proposal = nil
    do {
      let input = Input(Date: h.Date, Mode: mode, Revision: h.Revision, HeightMM: goal.HeightMM)
      proposal = try await API.request("health/estimate", body: JSONEncoder().encode(input))
    } catch { message = error.localizedDescription }
  }
  func save() async {
    busy = true
    defer { busy = false }
    message = ""
    let request =
      pending
      ?? Save(Date: h.Date, OperationID: UUID().uuidString, Revision: h.Revision, Goal: goal)
    pending = request
    do {
      let _: Ack = try await API.request("day", body: JSONEncoder().encode(request))
      pending = nil
      dismiss()
    } catch let e as API.Issue {
      pending = nil
      message = e.localizedDescription
    } catch { message = "保存結果が不明です。同じ操作を再送してください。" }
  }
}
