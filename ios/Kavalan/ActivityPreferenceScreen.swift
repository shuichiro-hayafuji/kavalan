import SwiftUI

struct ActivityPreferenceScreen: View {
  private let names = ["pause": "休む", "medium": "優先度を中にする", "low": "優先度を低にする"]
  @State private var book: ActivityPreferences?
  @State private var title: String
  @State private var start: Date
  @State private var end: Date
  @State private var limited = true
  @State private var mode = "pause"
  @State private var busy = false
  @State private var message = ""
  @FocusState private var typing: Bool
  let changed: () -> Void

  init(date: Date, title: String, changed: @escaping () -> Void) {
    _title = State(initialValue: title)
    _start = State(initialValue: date)
    _end = State(initialValue: date)
    self.changed = changed
  }

  private var rule: ActivityPreferences.Rule {
    .init(Title: title.trimmingCharacters(in: .whitespacesAndNewlines),
          Start: stamp(start), End: limited ? stamp(end) : "", Mode: mode)
  }

  private func summary(_ rule: ActivityPreferences.Rule) -> String {
    rule.Title + " ・ " + (names[rule.Mode] ?? rule.Mode) + "（" + rule.Start + " 〜 " + (rule.End.isEmpty ? "期限なし" : rule.End) + "）"
  }

  var body: some View {
    Form {
      Section("活動の優先期間・休止") {
        Text("同じ活動に期間が重なる方針があれば、最後に追加した方針を使います。最上位の予定は変わりません。")
        TextField("活動名", text: $title).focused($typing)
        Picker("方針", selection: $mode) {
          ForEach(["pause", "medium", "low"], id: \.self) { Text(names[$0] ?? $0).tag($0) }
        }
        DatePicker("開始日", selection: $start, displayedComponents: .date)
        Toggle("終了日を指定", isOn: $limited)
        if limited {
          DatePicker("終了日", selection: $end, in: start..., displayedComponents: .date)
        }
        if !rule.Title.isEmpty { Text(summary(rule)) }
        Button("方針を保存") {
          guard let book else { return }
          let next = (book.Rules ?? []) + [rule]
          Task { await save(book, next) }
        }.disabled(book == nil || rule.Title.isEmpty || rule.Title.unicodeScalars.count > 200)
      }
      if busy { ProgressView() }
      if !message.isEmpty { Text(message) }
      Button("方針を再読み込み") { Task { await load() } }
      if let book {
        let rules = book.Rules ?? []
        Section("保存した順") {
          if rules.isEmpty { Text("保存した方針はありません。") }
          ForEach(rules.indices, id: \.self) { index in
            VStack(alignment: .leading) {
              Text(summary(rules[index]))
              Button("この方針を解除", role: .destructive) {
                var next = rules
                next.remove(at: index)
                Task { await save(book, next) }
              }.buttonStyle(.borderless)
            }
          }
        }
      }
    }
    .navigationTitle("活動の方針")
    .toolbar { if typing { Button("入力完了") { typing = false } } }
    .onChange(of: start) { if end < start { end = start } }
    .disabled(busy)
    .task { await load() }
  }

  private func load() async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    do {
      book = try await ActivityPreferences.read()
      message = ""
    } catch { message = error.localizedDescription }
  }

  private func save(_ original: ActivityPreferences, _ rules: [ActivityPreferences.Rule]) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    changed()
    do {
      book = try await original.replacing(rules)
      message = rules.count < (original.Rules?.count ?? 0) ? "方針を解除しました。" : "方針を更新しました。"
    } catch let issue as API.Issue where issue.conflict {
      book = nil
      message = "別の端末で変更されたため未反映です。方針を再読み込みしてください。"
    } catch {
      book = nil
      message = "対象期間と保存結果を確認するため、方針を再読み込みしてください。"
    }
  }
}
