import Foundation

@main struct OwnerTaskCheck {
  static func main() async throws {
    let inspection = try await DestinationInspection.load()
    precondition(inspection.Configured)
    for row in [inspection.Calendar, inspection.ToDo] {
      precondition(row.Read == "読み取り可" && row.Target == "指定先と一致")
      precondition(row.Permission.hasSuffix("（許可あり）"))
    }
    let available = await OwnerTask.available()
    precondition(available)
    precondition(OwnerTask.Request(title: " ", deadline: nil) == nil)
    precondition(OwnerTask.Request(title: String(repeating: "あ", count: 201), deadline: nil) == nil)
    let plain = try await OwnerTask.candidate("資料整理をタスクに追加して")
    precondition(plain.title == "資料整理" && plain.deadline == nil)
    let dated = try await OwnerTask.candidate("資料整理 期限２０３２年２月２９日")
    precondition(dated.title == "資料整理" && dated.deadline.map(stamp) == "2032-02-29")
    for line in ["明日までに読書", "予定に追加", "資料整理 期限2031年2月29日"] {
      do { _ = try await OwnerTask.candidate(line); preconditionFailure("不明確な依頼を採用しました") } catch {}
    }
    let empty = try await OwnerTask.history()
    precondition(empty.isEmpty)
    for due in ["", "2032-02-29"] {
      let request = OwnerTask.Request(title: " 準備 ", deadline: diaryDate(due))!
      precondition(request.Task.Due == due && request.Task.Title == "準備")
      for _ in 0..<2 {
        let outcome = await OwnerTask.submit(request)
        precondition(outcome == .confirmed)
      }
      let history = try await OwnerTask.history(check: request.Key)
      let matches = history.filter { $0.Key == request.Key }
      precondition(matches.count == 1 && matches[0].Due == due && matches[0].Outcome == .confirmed)
    }
    let stored = try await OwnerTask.history()
    for row in stored {
      do {
        _ = try await OwnerTask.history(retry: row)
        preconditionFailure("確認済みの再試行")
      } catch {}
      let stale = OwnerTask.Receipt(Key: row.Key, Title: row.Title, Due: row.Due, Outcome: .failed)
      let current = try await OwnerTask.history(retry: stale)
      precondition(current.first { $0.Key == row.Key }?.Outcome == .confirmed)
    }
    let rows = try await OwnerTask.history()
    precondition(rows.count == 2)
    do {
      _ = try await OwnerTask.history(check: "missing-operation")
      preconditionFailure("存在しない依頼を照合できました。")
    } catch {}
  }
}
