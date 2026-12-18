import SwiftUI

struct OwnerTaskScreen: View {
  @Environment(\.dismiss) private var dismiss
  @Binding var pending: OwnerTask.Request?
  @State private var title = ""
  @State private var dated = false
  @State private var due = Date()
  @State private var notice = ""
  @State private var busy = false
  @State private var history: [OwnerTask.Receipt]?
  @State private var historyNotice = ""

  var body: some View {
    NavigationStack {
      Form {
        Section("Microsoft To Do の専用リスト「KAVALAN」") {
          if let pending {
            Text(pending.Task.Title)
            Text(pending.Task.Due.isEmpty ? "期限なし" : pending.Task.Due)
            Text("登録結果は未確認です。登録済みの可能性がある場合は照合だけを行います。")
            Button("同じ依頼で再試行") { Task { await send(pending) } }
          } else {
            TextField("件名", text: $title)
            Toggle("期限を指定", isOn: $dated)
            if dated {
              DatePicker("期限", selection: $due, displayedComponents: .date)
            }
            let request = OwnerTask.Request(title: title, deadline: dated ? due : nil)
            Button("タスクを登録") {
              if let request { Task { await send(request) } }
            }.disabled(request == nil)
          }
          if !notice.isEmpty { Text(notice) }
          if busy { ProgressView() }
        }
        Section("単独で依頼したタスク") {
          Button("登録履歴を確認") { Task { await inspect() } }
          if !historyNotice.isEmpty { Text(historyNotice) }
          if let history {
            Text("登録時の記録です。現在の内容や完了状況は Microsoft To Do で確認してください。")
              .font(.footnote).foregroundStyle(.secondary)
            if history.isEmpty { Text("履歴はありません。") }
            ForEach(history, id: \.Key) { row in
              VStack(alignment: .leading, spacing: 6) {
                Text(row.Title)
                Text((row.Due.isEmpty ? "期限なし" : row.Due) + " ・ " + row.Outcome.label)
                  .font(.subheadline)
                if row.Outcome == .unknown {
                  Button("To Do と照合（再送なし）") { Task { await inspect(row.Key) } }
                    .buttonStyle(.bordered)
                }
              }
            }
          }
        }
      }.disabled(busy)
        .navigationTitle("タスク").navigationBarTitleDisplayMode(.inline)
        .toolbar { Button("閉じる") { dismiss() }.disabled(busy) }
    }.interactiveDismissDisabled(busy)
  }

  private func send(_ request: OwnerTask.Request) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    pending = request
    history = nil
    historyNotice = ""
    notice = ""
    switch await OwnerTask.submit(request) {
    case .confirmed:
      confirmed(request)
    case .failed:
      title = request.Task.Title
      dated = !request.Task.Due.isEmpty
      due = diaryDate(request.Task.Due) ?? Date()
      pending = nil
      notice = "登録できませんでした。内容を確認して再試行してください。"
    case .unknown, .unchecked:
      break
    }
  }

  private func confirmed(_ request: OwnerTask.Request) {
    pending = nil
    title = ""
    dated = false
    notice = "「" + request.Task.Title + "」の登録を確認しました。"
  }

  private func inspect(_ key: String? = nil) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    historyNotice = ""
    do {
      let rows = try await OwnerTask.history(check: key)
      history = rows
      if let row = rows.first(where: { $0.Key == key }) {
        historyNotice = row.Title + " ・ " + row.Outcome.label
      }
      if let pending, rows.contains(where: { $0.Key == pending.Key && $0.Outcome == .confirmed }) {
        confirmed(pending)
      }
    } catch {
      history = nil
      historyNotice = "履歴を取得できませんでした。新しく登録する前にもう一度確認してください。"
    }
  }
}
