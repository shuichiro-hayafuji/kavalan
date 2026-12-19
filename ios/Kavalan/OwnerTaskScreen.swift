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

  @State private var source = ""
  @State private var suggestion: OwnerTask.Candidate?
  @State private var explaining = false
  @FocusState private var typing: Bool

  private var candidateEntry: some View {
    DisclosureGroup("文章からタスクを入力", isExpanded: $explaining) {
      TextField("タスク1件の依頼", text: $source)
        .focused($typing)
        .onChange(of: source) { _, _ in suggestion = nil; notice = "" }
      Text("期限を付ける場合は「資料整理 期限2032年3月18日」のように入力してください。").font(.footnote)
      Button("AIを使わず整理") {
        typing = false
        busy = true
        notice = ""
        suggestion = nil
        Task {
          defer { busy = false }
          do { suggestion = try await OwnerTask.candidate(source) }
          catch { notice = error.localizedDescription }
        }
      }.disabled(source.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
      if let suggestion {
        Text(suggestion.title + " ・ " + (suggestion.deadline.map(stamp) ?? "期限なし"))
        Text("件名と期限を置き換えます。登録は行いません。").font(.footnote)
        Button("タスク候補を反映") {
          title = suggestion.title
          dated = suggestion.deadline != nil
          due = suggestion.deadline ?? Date()
          self.suggestion = nil
          source = ""
          explaining = false
        }
      }
    }
  }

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
            candidateEntry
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
                if row.Outcome == .failed || row.Outcome == .unchecked {
                  Button("この内容で登録を再試行") { Task { await inspect(retry: row) } }
                    .buttonStyle(.bordered)
                }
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
        .toolbar {
          if typing { Button("入力完了") { typing = false } }
          Button("閉じる") { dismiss() }.disabled(busy)
        }
    }.interactiveDismissDisabled(busy)
  }

  private func send(_ request: OwnerTask.Request) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    source = ""
    suggestion = nil
    explaining = false
    pending = request
    history = nil
    historyNotice = ""
    notice = ""
    switch await OwnerTask.submit(request) {
    case .confirmed:
      confirmed(request)
    case .failed:
      title = ""
      dated = false
      pending = nil
      notice = "登録に失敗しました。登録履歴から同じ依頼で再試行できます。"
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

  private func inspect(_ key: String? = nil, retry: OwnerTask.Receipt? = nil) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    historyNotice = ""
    if retry != nil { notice = "" }
    do {
      let rows = try await OwnerTask.history(check: key, retry: retry)
      history = rows
      if let row = rows.first(where: { $0.Key == (retry?.Key ?? key) }) {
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

struct DestinationPanel: View {
  let refresh: () -> Void
  @Environment(\.scenePhase) private var scene
  @State private var confirming = false
  @State private var notice = ""
  @State private var result: DestinationInspection?
  @State private var busy = false
  @State private var failed = false

  var body: some View {
    DisclosureGroup("予定とタスクの保存先") {
      VStack(alignment: .leading, spacing: 12) {
        Text("Microsoft に接続済みの場合、予定表とリストの設定を読み取ります。予定やタスクの登録は行いません。")
        Button(busy ? "確認中…" : "保存先と権限を確認") {
          Task { await inspect() }
        }.disabled(busy || confirming)
        if !notice.isEmpty { Text(notice) }
        if failed {
          Text("確認できませんでした。通信状態を確認して再試行してください。")
        }
        if let result {
          if !result.Configured { Text("Microsoft との接続は未設定です。") }
          if result.canLink {
            if API.ownerBuild, let origin = API.configuration?.origin,
              let url = URL(string: origin + "/")
            {
              Link("本人用WebでMicrosoft連携を管理", destination: url)
              Text("ブラウザで本人確認後、「予定とタスクの保存先」を開いてください。アプリに戻ったらもう一度保存先を確認してください。")
            }
            if result.Configured {
              if confirming {
                Text("すべての端末で Microsoft との接続を切断しますか？").bold()
                Text("Microsoft 側の同意と登録済みの予定やタスクは残ります。")
                HStack {
                  Button("キャンセル") { confirming = false }
                    .accessibilityIdentifier("cancelMicrosoftDisconnect")
                  Button("切断する", role: .destructive) {
                    confirming = false
                    Task { await disconnect(result) }
                  }
                  .accessibilityIdentifier("confirmMicrosoftDisconnect")
                }.buttonStyle(.bordered)
              } else {
                Button("KAVALAN から切断", role: .destructive) { confirming = true }
                  .buttonStyle(.bordered)
                  .accessibilityIdentifier("disconnectMicrosoft")
              }
            }
          }
          destination(result.Calendar)
          destination(result.ToDo)
          Text("この確認では実際の書き込みと登録後の再取得は検証していません。")
        }
      }.font(.subheadline).padding(.top, 8)
    }
    .onChange(of: scene) { _, phase in
      if phase != .active { result = nil; confirming = false }
    }
  }

  private func disconnect(_ connection: DestinationInspection) async {
    guard !busy else { return }
    busy = true
    result = nil
    do {
      try await connection.disconnect()
      notice = "KAVALAN から切断しました。"
    } catch {
      notice = "切断を確認できません。保存先と権限をもう一度確認してください。"
    }
    busy = false
    refresh()
  }

  private func destination(_ row: DestinationInspection.Row) -> some View {
    GroupBox {
      VStack(alignment: .leading, spacing: 6) {
        Text(row.Name).bold()
        Text("読み取り　" + row.Read)
        Text("保存先　" + row.Target)
        Text("必要な委任権限　" + row.Permission)
      }.frame(maxWidth: .infinity, alignment: .leading)
    }
  }

  private func inspect() async {
    guard !busy else { return }
    busy = true
    failed = false
    result = nil
    notice = ""
    do { result = try await DestinationInspection.load() } catch { failed = true }
    refresh()
    busy = false
  }
}
