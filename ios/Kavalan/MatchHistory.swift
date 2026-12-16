import SwiftUI

struct MatchHistory: View {
  private struct Entry: Decodable {
    let CSV, Scheduled: FactInput.Event
    let CSVSource: String
    let CanLink, Same, CSVIncluded, ScheduledIncluded: Bool
    var label: String { Same ? "同じ取引（明細のみ計上）" : "別の取引（両方を計上）" }
  }
  private struct History: Decodable {
    let Version: String
    let Items: [Entry]?
  }
  private struct Change: Decodable {
    let ID, Version: String
    let Original, Updated: Entry
    let Before, After: FactInput.Scenario
  }
  @Environment(\.dismiss) private var dismiss
  @State private var history: History?
  @State private var change: Change?
  @State private var busy = false
  @State private var error = ""
  @State private var token: FactInput.Token?
  @State private var saved: FactInput.Result?
  var body: some View {
    NavigationStack {
      Form {
        if let saved {
          Text("照合結果を訂正しました。")
          SavedForecast(current: saved.Current)
        } else if let change {
          Section("訂正内容") {
            Text("変更前　" + change.Original.label)
            Text("変更後　" + change.Updated.label)
            details(change.Updated)
          }
          ForecastImpact(
            dates: Array(Set([change.Updated.Scheduled.Date, change.Updated.CSV.Date])).sorted(),
            before: change.Before, after: change.After)
        } else if let history {
          let items = history.Items ?? []
          if items.isEmpty { Text("保存済みの照合結果はありません。") }
          ForEach(items.indices, id: \.self) { i in
            let entry = items[i]
            Section(entry.label) {
              details(entry)
              if entry.Same || entry.CanLink {
                Button(entry.Same ? "別々に計上して試算" : "明細だけで試算") { preview(entry, history.Version) }
              } else {
                Text("ほかの照合を解除するか、取引の確度を確認してください。")
              }
            }
          }
        }
      }.disabled(busy)
        .navigationTitle("照合結果の見直し").navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) {
            Button(saved != nil ? "完了" : change == nil ? "閉じる" : "破棄") {
              if let change {
                run {
                  try await FactInput.discard(id: change.ID)
                  self.change = nil
                }
              } else {
                dismiss()
              }
            }.disabled(busy || token != nil)
          }
        }
        .interactiveDismissDisabled(change != nil || busy)
        .safeAreaInset(edge: .bottom) {
          VStack {
            if busy { ProgressView() }
            if !error.isEmpty { Text(error).foregroundStyle(.red).font(.footnote) }
            if let change {
              Button(token == nil ? "照合の訂正を反映" : "反映結果を確認") { confirm(change) }.buttonStyle(
                .borderedProminent)
            }
          }.padding().disabled(busy)
        }
        .task { run { history = try await API.request("matches") } }
    }
  }
  @ViewBuilder private func details(_ entry: Entry) -> some View {
    Text(entry.CSVSource + "　" + entry.CSV.label)
    Text("予定　" + entry.Scheduled.label)
    if entry.CSVIncluded { Text("明細は基準残高に反映済みです。") }
    if !entry.Same && entry.ScheduledIncluded { Text("予定は基準残高に反映済みです。") }
  }
  private func run(_ action: @escaping @MainActor () async throws -> Void) {
    guard !busy else { return }
    busy = true
    error = ""
    Task {
      defer { busy = false }
      do { try await action() } catch let issue as API.Issue {
        token = nil
        error = issue.localizedDescription
      } catch { self.error = "通信に失敗しました。もう一度お試しください。" }
    }
  }
  private func preview(_ entry: Entry, _ version: String) {
    run {
      let body = [
        "Version": version, "CSV": entry.CSV.ID, "Scheduled": entry.Scheduled.ID,
        "Choice": entry.Same ? "distinct" : "same",
      ]
      change = try await API.request("facts/rematch", body: JSONEncoder().encode(body))
    }
  }
  private func confirm(_ change: Change) {
    run {
      let request =
        token
        ?? FactInput.Token(ID: change.ID, Version: change.Version, OperationID: UUID().uuidString)
      token = request
      saved = try await FactInput.confirm(request)
      token = nil
      self.change = nil
    }
  }
}
