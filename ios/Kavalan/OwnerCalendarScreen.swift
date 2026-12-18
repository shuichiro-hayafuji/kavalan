import SwiftUI

struct OwnerCalendarScreen: View {
  let historyOnly: Bool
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
  @State private var taskAccess = false
  @State private var options: [Plan.TaskOption]?
  @State private var approved = Set<String>()
  @FocusState private var typing: Bool

  var body: some View {
    NavigationStack {
      Form {
        Section {
          Text(historyOnly ? "保存済みの予定です。Outlook への登録は利用できません。" : "Outlook の既定予定表 ・ 日本時間")
          if busy { ProgressView() }
          if !error.isEmpty { Text(error).foregroundStyle(.red) }
          if history == nil {
            Button("確定履歴を確認") { loadHistory() }
          } else if !historyOnly {
            Button("予定案に戻る") { history = nil; error = "" }
          }
        }
        if let history {
          records(history)
        } else if !historyOnly, let draft {
          review(draft)
        } else if !historyOnly {
          entry
        }
      }
      .scrollDismissesKeyboard(.interactively)
      .disabled(busy)
      .navigationTitle(historyOnly || history != nil ? "確定履歴" : draft == nil ? "予定を組む" : "予定案の確認")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        if typing { Button("入力完了") { typing = false } }
        Button("閉じる") { dismiss() }.disabled(busy)
      }
    }.interactiveDismissDisabled(busy)
      .task {
        if historyOnly { loadHistory() }
        else { taskAccess = await OwnerTask.available() }
      }
  }

  // 行が消えた直後にも、画面遷移中のコントロールから読み書きが届く。
  private func row<T: Identifiable>(_ item: T, in values: Binding<[T]>) -> Binding<T> {
    Binding(
      get: { values.wrappedValue.first { $0.id == item.id } ?? item },
      set: { value in
        guard let index = values.wrappedValue.firstIndex(where: { $0.id == item.id }) else { return }
        values.wrappedValue[index] = value
      })
  }

  private func times(_ value: Binding<Plan.Interval>) -> some View {
    HStack {
      TextField("開始時刻", text: value.start).keyboardType(.numberPad).focused($typing)
      Text("〜")
      TextField("終了時刻", text: value.end).keyboardType(.numberPad).focused($typing)
    }
  }

  private var sources: some View {
    Section {
      DisclosureGroup("既存のタスクを予定に入れる") {
        Text("専用リスト「KAVALAN」から未完了のタスクを選びます。予定に入れても元のタスクは残ります。").font(.footnote)
        Button("候補を取得") {
          options = nil
          run { options = try await Plan.options() }
        }
        if let options {
          if options.isEmpty { Text("未完了のタスクはありません。") }
          ForEach(Array(options.enumerated()), id: \.element.ID) { index, item in
            let used = inputs.contains { $0.title.trimmingCharacters(in: .whitespacesAndNewlines) == item.Title }
            Button {
              do {
                let input = try item.input()
                Plan.Candidates(slots: [], activities: [input]).apply(free: &free, inputs: &inputs)
                error = ""
              } catch { self.error = error.localizedDescription }
            } label: {
              VStack(alignment: .leading) {
                Text("\(index + 1). " + item.Title)
                Text((item.Due.isEmpty ? "期限なし" : item.Due) + " ・ " + String(item.ID.suffix(8))).font(.footnote)
                Text(used ? "同名の活動があります" : "活動に追加")
              }
            }.disabled(used).accessibilityIdentifier("sourceTask-\(index)")
          }
        }
      }
    }
  }

  @ViewBuilder private var entry: some View {
    if taskAccess { sources }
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
      ForEach(free) { slot in
        times(row(slot, in: $free))
        if free.count > 1 {
          Button("この枠を削除") { free.removeAll { $0.id == slot.id } }
        }
      }
      Button("空き時間を追加") { free.append(Plan.Interval()) }
    }
    ForEach(inputs) { item in
      let input = row(item, in: $inputs)
      Section("やりたいこと") {
        if let original = item.source {
          Text(original.Title).bold()
          Text("To Do ・ " + String(original.ID.suffix(8)) + " ・ " + (original.Due.isEmpty ? "期限なし" : original.Due))
        } else {
          TextField("活動名", text: input.title).focused($typing)
        }
        Picker("優先度", selection: input.priority) {
          Text("最上位・固定").tag("high")
          Text("中").tag("medium")
          Text("低").tag("low")
        }
        if item.priority == "high" {
          times(input.fixed)
        } else {
          HStack {
            Text("所要時間（分）")
            TextField("空欄は30分", text: input.minutes).keyboardType(.numberPad)
              .multilineTextAlignment(.trailing).focused($typing)
          }
          if item.source == nil {
            Toggle("期限を指定", isOn: Binding(get: { item.deadline != nil },
              set: { input.deadline.wrappedValue = $0 ? date : nil }))
            if item.deadline != nil {
              DatePicker("期限", selection: Binding(get: { item.deadline ?? date },
                set: { input.deadline.wrappedValue = $0 }), displayedComponents: .date)
            }
          }
        }
        if item.source != nil {
          Button("候補から外す（元のタスクは残す）") {
            inputs.removeAll { $0.id == item.id }
            if inputs.isEmpty { inputs = [Plan.Input()] }
          }
        } else if inputs.count > 1 {
          Button("この活動を削除") { inputs.removeAll { $0.id == item.id } }
        }
      }
    }
    Button("活動を追加") { inputs.append(Plan.Input()) }
    Button("予定案を作る") {
      run {
        let result = try await Plan.propose(date: stamp(date), free: free, inputs: inputs)
        initial = Set(result.Preview.Review.Events.map(\.ID))
        approved = []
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
      ForEach(edits) { edit in
        let change = row(edit, in: $edits)
        Section(edit.title) {
          Toggle("予定に入れる", isOn: change.selected)
            .onChange(of: edit.selected) { _, _ in change.keep.wrappedValue = nil }
          if edit.selected {
            times(change.time)
          } else if edit.priority == "medium" && initial.contains(edit.id) {
            if current.links[edit.title] != nil {
              Text("元のタスクを残します。新しく登録しません。")
            } else if taskAccess {
              Picker("To Do に残しますか？", selection: change.keep) {
                Text("選択してください").tag(nil as Bool?)
                Text("残す（専用リストに追加）").tag(true as Bool?)
                Text("残さない").tag(false as Bool?)
              }.pickerStyle(.menu)
            } else { Text("To Do が未接続のためタスクは作成しません。") }
          }
        }
      }
      Button("調整した案を確認") {
        run {
          var choices = edits
          if !taskAccess {
            for index in choices.indices { choices[index].keep = false }
          }
          draft = try await Plan.adjust(current, edits: choices, initial: initial)
          editing = false
        }
      }
      Button("調整をやめる") { editing = false; error = "" }
    } else {
      Button("時間・採用を調整") {
        edits = current.Preview.Plan.Decisions.filter { $0.Priority != "high" }.map(Plan.Edit.init)
        for index in edits.indices where !edits[index].selected {
          let id = edits[index].id
          edits[index].keep = current.retained.contains { $0.ID == id }
        }
        approved = []
        editing = true
      }
      Button("入力に戻る") { draft = nil; error = "" }
      Section {
        Text("採用した予定を Outlook の既定予定表に登録します。開始時刻を過ぎた予定は登録しません。")
        if !current.retained.isEmpty {
          Text("To Do の専用リストに追加するタスク").bold()
          ForEach(current.retained, id: \.ID) { task in
            Text(task.Title + " ・ " + (task.Due.isEmpty ? "期限なし" : task.Due))
          }
        }
        if !current.deletionIDs.isEmpty {
          Text("最初の案から外した低優先度の元タスクです。予定の結果が未確認の間は削除を保留します。全件が開始時刻を過ぎて未登録でも、照合後に削除します。")
          ForEach(current.Preview.removals, id: \.TaskID) { task in
            Toggle("「" + task.Title + "」（" + String(task.TaskID.suffix(8)) + "）を専用リストから削除する",
              isOn: Binding(get: { approved.contains(task.TaskID) }, set: { value in
                if value { approved.insert(task.TaskID) } else { approved.remove(task.TaskID) }
              }))
          }
          Text("残す場合は「入力に戻る」で元のタスクを候補から外してください。").font(.footnote)
        }
        Button(confirmationLabel(current)) {
          run(writing: true) { present(try await Plan.confirm(current, approved: approved)) }
        }.disabled(approved != Set(current.deletionIDs))
      }
    }
  }

  private func confirmationLabel(_ draft: Plan.Draft) -> String {
    if !draft.retained.isEmpty {
      return draft.deletionIDs.isEmpty ? "予定とタスクの登録を確定" : "予定登録とタスクの追加・削除を確定"
    }
    return draft.deletionIDs.isEmpty ? "Outlook に登録する" : "予定登録とタスク削除を確定"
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
              let missed = record.missed(row.ID)
              if missed { Text("未実施として記録済み") }
              Button(missed ? "未実施の記録を取り消す" : "未実施として記録する") {
                run {
                  present(try await Plan.setMissed(key: key, record: record, id: row.ID, missed: !missed))
                }
              }.buttonStyle(.borderless)
            }
          }
          ForEach(Array(record.Preview.removals.enumerated()), id: \.element.TaskID) { i, task in
            Text("To Do ・ " + task.Title + " ・ " + record.Events.deletion(i))
          }
          ForEach(Array(record.Preview.additions.enumerated()), id: \.element.ID) { i, task in
            let writes = record.Tasks?.Writes ?? []
            Text("To Do ・ " + task.Title + " ・ " + (writes.indices.contains(i) ? writes[i].label : "結果未確認"))
          }
          if record.Events.NeedsLogin == true || record.Tasks?.NeedsLogin == true {
            Text("登録先に再ログインして結果を確認してください。")
          }
          if !historyOnly && record.retry && ((record.Preview.removals.isEmpty && record.Tasks == nil) || taskAccess) {
            if record.unknown {
              Text("結果が不明な登録だけを照合します。新規登録や削除は行いません。")
              Button("登録結果だけを照合") {
                run { present(try await Plan.check(key: key, record: record)) }
              }
            }
            if record.Tasks != nil { Text("To Do の登録も再開します。結果が不明なタスクは照合のみ行います。") }
            if !record.Preview.removals.isEmpty { Text("予定の照合後に、確定した元タスクの削除も再開します。") }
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
      options = nil
      approved = []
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
