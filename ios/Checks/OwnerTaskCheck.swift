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
    let rows = try await OwnerTask.history()
    precondition(rows.count == 2)
    do {
      _ = try await OwnerTask.history(check: "missing-operation")
      preconditionFailure("存在しない依頼を照合できました。")
    } catch {}
  }
}
