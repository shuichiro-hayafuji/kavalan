import SwiftUI

struct OwnerCalendarScreen: View {
  typealias Plan = OwnerCalendar
  @Environment(\.dismiss) private var dismiss
  @State private var date = Date()
  @State private var free = [Plan.Interval()]
  @State private var inputs = [Plan.Input()]
  @State private var draft: Plan.Draft?
  @State private var initial = Set<String>()
  @State private var edits = [Plan.Edit]()
  @State private var editing = false
  @State private var history: Plan.History?
  @State private var busy = false
  @State private var error = ""
  @State private var source = ""
  @State private var candidates: Plan.Candidates?
  @State private var explaining = false
  @FocusState private var typing: Bool

  var body: some View {
    NavigationStack {
      Form {
        Section {
          Text("Outlook の既定予定表 ・ 日本時間")
          if busy { ProgressView() }
          if !error.isEmpty { Text(error).foregroundStyle(.red) }
          if history == nil {
            Button("確定履歴を確認") { loadHistory() }
          } else {
            Button("予定案に戻る") { history = nil; error = "" }
          }
        }
        if let history {
          records(history)
        } else if let draft {
          review(draft)
        } else {
          entry
        }
      }
      .scrollDismissesKeyboard(.interactively)
      .disabled(busy)
      .navigationTitle(history != nil ? "確定履歴" : draft == nil ? "予定を組む" : "予定案の確認")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        if typing { Button("入力完了") { typing = false } }
        Button("閉じる") { dismiss() }.disabled(busy)
      }
    }.interactiveDismissDisabled(busy)
  }

  private func times(_ value: Binding<Plan.Interval>) -> some View {
    HStack {
      TextField("開始時刻", text: value.start).keyboardType(.numberPad).focused($typing)
      Text("〜")
      TextField("終了時刻", text: value.end).keyboardType(.numberPad).focused($typing)
    }
  }

  @ViewBuilder private var entry: some View {
    Section {
      DisclosureGroup("文章から予定を入力", isExpanded: $explaining) {
        Text("空き時間と活動を1行ずつ入力してください。例：9時から11時、次の行に「読書 30分」。")
          .font(.footnote)
        TextField("予定の説明", text: $source, axis: .vertical)
          .lineLimit(2...8).focused($typing)
          .accessibilityIdentifier("calendarSource")
          .textInputAutocapitalization(.never).autocorrectionDisabled()
          .onChange(of: source) { _, _ in candidates = nil }
        Button("AIを使わず行ごとに整理") {
          run { candidates = try await Plan.candidates(source) }
        }.disabled(source.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        if let candidates {
          ForEach(candidates.slots) { slot in Text("空き時間　\(slot.start) 〜 \(slot.end)") }
          ForEach(candidates.activities) { item in
            let duration = item.minutes.isEmpty ? "30分と仮定" : item.minutes + "分"
            let due = item.deadline.map { " ・ 期限 " + stamp($0) } ?? ""
            Text(item.title + " ・ " + (item.priority == "low" ? "低" : "中") + " ・ " + duration + due)
          }
          Text("入力済みの空き時間と活動を残して追加します。登録は行いません。").font(.footnote)
          Button("候補を入力欄に反映") {
            candidates.apply(free: &free, inputs: &inputs)
            self.candidates = nil
            source = ""
            explaining = false
            error = ""
          }
        }
      }
    }
    Section("空き時間") {
      Text("Outlook で確認した空き時間を入力してください。午前9時は0900です。").font(.footnote)
      DatePicker("対象日", selection: $date, displayedComponents: .date)
      Button("明日を選ぶ") {
        if let tomorrow = Calendar.current.date(byAdding: .day, value: 1, to: Date()) { date = tomorrow }
      }
      ForEach($free) { $slot in
        times($slot)
        if free.count > 1 {
          Button("この枠を削除") { free.removeAll { $0.id == slot.id } }
        }
      }
      Button("空き時間を追加") { free.append(Plan.Interval()) }
    }
    ForEach($inputs) { $item in
      Section("やりたいこと") {
        TextField("活動名", text: $item.title).focused($typing)
        Picker("優先度", selection: $item.priority) {
          Text("最上位・固定").tag("high")
          Text("中").tag("medium")
          Text("低").tag("low")
        }
        if item.priority == "high" {
          times($item.fixed)
        } else {
          HStack {
            Text("所要時間（分）")
            TextField("空欄は30分", text: $item.minutes).keyboardType(.numberPad)
              .multilineTextAlignment(.trailing).focused($typing)
          }
          Toggle("期限を指定", isOn: Binding(get: { item.deadline != nil },
            set: { item.deadline = $0 ? date : nil }))
          if item.deadline != nil {
            DatePicker("期限", selection: Binding(get: { item.deadline ?? date },
              set: { item.deadline = $0 }), displayedComponents: .date)
          }
        }
        if inputs.count > 1 {
          Button("この活動を削除") { inputs.removeAll { $0.id == item.id } }
        }
      }
    }
    Button("活動を追加") { inputs.append(Plan.Input()) }
    Button("予定案を作る") {
      run {
        let result = try await Plan.propose(date: stamp(date), free: free, inputs: inputs)
        initial = Set(result.Preview.Review.Events.map(\.ID))
        draft = result
      }
    }
  }

  private func timeLabel(_ row: Plan.Decision) -> String {
    guard let t = row.When else { return "今回は見送り" }
    return String(format: "%02d:%02d 〜 %02d:%02d", t.Start / 60, t.Start % 60, t.End / 60, t.End % 60)
  }

  @ViewBuilder private func review(_ current: Plan.Draft) -> some View {
    Section(current.Preview.Date) {
      ForEach(current.Preview.Plan.Decisions, id: \.ID) { row in
        if !editing || row.Priority == "high" {
          VStack(alignment: .leading, spacing: 5) {
            Text(row.Title).bold()
            Text(timeLabel(row))
            Text(row.Reason).font(.footnote)
          }
        }
      }
    }
    if editing {
      ForEach($edits) { $edit in
        Section(edit.title) {
          Toggle("予定に入れる", isOn: $edit.selected)
          if edit.selected { times($edit.time) }
        }
      }
      Button("調整した案を確認") {
        run {
          draft = try await Plan.adjust(current, edits: edits, initial: initial)
          editing = false
        }
      }
      Button("調整をやめる") { editing = false; error = "" }
    } else {
      Button("時間・採用を調整") {
        edits = current.Preview.Plan.Decisions.filter { $0.Priority != "high" }.map(Plan.Edit.init)
        editing = true
      }
      Button("入力に戻る") { draft = nil; error = "" }
      Section {
        Text("採用した予定を Outlook の既定予定表に登録します。開始時刻を過ぎた予定は登録しません。")
        Button("Outlook に登録する") {
          run(writing: true) { present(try await Plan.confirm(current)) }
        }
      }
    }
  }

  @ViewBuilder private func records(_ saved: Plan.History) -> some View {
    if saved.isEmpty { Text("確定した予定はありません。") }
    ForEach(saved.keys.sorted { saved[$0]!.Preview.Date > saved[$1]!.Preview.Date }, id: \.self) { key in
      if let record = saved[key] {
        Section(record.Preview.Date) {
          ForEach(Array(record.Preview.Review.Events.enumerated()), id: \.element.ID) { i, row in
            VStack(alignment: .leading, spacing: 5) {
              Text(row.Title).bold()
              Text(timeLabel(row))
              Text(record.Events.Writes.indices.contains(i) ? record.Events.Writes[i].label : "結果未確認")
            }
          }
          if record.retry {
            Text("結果不明の予定は照合のみ行います。登録失敗と未送信の予定は開始前に限り再試行します。")
            Button("登録結果を確認・再試行") {
              run(writing: true) { present(try await Plan.resume(key: key, record: record)) }
            }
          }
        }
      }
    }
    Button("履歴を更新") { loadHistory() }
  }

  private func loadHistory() {
    run { present(try await Plan.history()) }
  }

  private func present(_ saved: Plan.History) {
    if let draft, saved[draft.Key]?.Preview.Digest == draft.Preview.Digest {
      self.draft = nil
      editing = false
      free = [Plan.Interval()]
      inputs = [Plan.Input()]
    }
    history = saved
  }

  private func run(writing: Bool = false, _ work: @escaping @MainActor () async throws -> Void) {
    guard !busy else { return }
    busy = true
    typing = false
    error = ""
    Task {
      defer { busy = false }
      do { try await work() }
      catch {
        self.error = writing ? "登録結果を確認できません。確定履歴を確認してください。" : error.localizedDescription
      }
    }
  }
}
