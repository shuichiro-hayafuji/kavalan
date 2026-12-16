import SwiftUI

struct WeekScreen: View {
  let date: String
  @State private var report: WeekReport?
  @State private var draft = ""
  @State private var busy = false
  @State private var message = ""
  @State private var pending: WeekReport.Note?
  @State private var conflict = false
  @State private var needsRefresh = false
  @FocusState private var typing: Bool

  var body: some View {
    Form {
      if let week = report {
        Section(week.Start + " 〜 " + week.End) {
          Text(week.Count == 0 ? "購入記録はありません。" : "購入\(week.Count)件　計\(week.Spent)円")
          if !week.Covered { Text("家計の対象期間外を含みます。").foregroundStyle(.secondary) }
          if week.MealDays == 0 {
            Text("食事の記録はありません。")
          } else {
            Text("食事の記録 \(week.MealDays)日")
            Text(week.KnownDays == 0 ? "熱量は不明です。" : "判明分の合計 \(week.Kcal) kcal")
            Text("朝昼晩の記録がそろい、熱量不明の品がない日 \(week.CompleteDays)日")
          }
          if week.Weights > 0 {
            Text("体重 \(week.Weights)日　平均 " + String(format: "%.3f kg", Double(week.Average) / 1000))
          } else {
            Text("体重の記録はありません。")
          }
          Text(week.Planned == 0 ? "確定した計画はありません。" : "確定した計画 \(week.Planned)件　未実施の申告 \(week.Missed)件")
          Text("外部カレンダーは未接続です。").foregroundStyle(.secondary)
        }
        if let start = diaryDate(week.Start), let next = adjacentWeek(start, offset: 1) {
          NavigationLink("翌週を考える") { WeekChoiceScreen(start: stamp(next)) }
            .disabled(draft != week.Reflection || pending != nil || needsRefresh)
        }
        Section("この週のメモ") {
          if conflict && !needsRefresh {
            Text("保存されているメモ")
            Text(week.Reflection.isEmpty ? "（空欄）" : week.Reflection)
            Button("保存済みの内容を入力欄に戻す") {
              draft = week.Reflection
              conflict = false
              message = ""
            }
          }
          TextField("振り返りを入力", text: $draft, axis: .vertical)
            .lineLimit(2...8).focused($typing).accessibilityIdentifier("weekNote")
            .disabled(pending != nil)
          if draft.unicodeScalars.count > 1000 { Text("1,000文字以内で入力してください。") }
          Button(pending != nil ? "保存結果を確認" : conflict ? "入力中の内容で更新" : "メモを保存") {
            typing = false
            Task { await save(week) }
          }.disabled(needsRefresh || draft == week.Reflection || draft.unicodeScalars.count > 1000)
        }
      }
      if busy { ProgressView() }
      if !message.isEmpty { Text(message) }
      if pending == nil {
        Button("最新の記録を確認") { Task { await refresh() } }
      }
    }
    .disabled(busy)
    .interactiveDismissDisabled(busy || pending != nil)
    .navigationTitle("週のまとめ")
    .toolbar {
      if typing { Button("入力完了") { typing = false } }
    }
    .task(id: date) { if report == nil { await refresh() } }
  }

  private func refresh() async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    let keep = conflict || (report.map { draft != $0.Reflection } ?? false)
    do {
      let latest = try await WeekReport.read(date)
      try Task.checkCancellation()
      conflict = keep && latest.Reflection != draft && (conflict || latest.Reflection != report?.Reflection)
      report = latest
      if !keep { draft = latest.Reflection }
      needsRefresh = false
      message = conflict ? "別の更新がありました。入力を残しています。保存済みの内容を確認してください。" : ""
    } catch {
      message = error.localizedDescription
    }
  }

  private func save(_ week: WeekReport) async {
    guard !busy else { return }
    busy = true
    let note = pending ?? WeekReport.Note(week, text: draft)
    pending = note
    do {
      let saved = try await note.save()
      report = saved
      draft = saved.Reflection
      pending = nil
      conflict = false
      message = "メモを保存しました。"
    } catch let issue as API.Issue where issue.conflict {
      pending = nil
      needsRefresh = true
      conflict = true
      busy = false
      await refresh()
      return
    } catch let issue as API.Issue {
      pending = nil
      message = issue.localizedDescription
    } catch {
      message = "保存結果を確認できませんでした。同じ内容で再確認できます。"
    }
    busy = false
  }
}
