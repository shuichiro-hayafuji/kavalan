import Foundation

@main struct OwnerCalendarCheck {
  static func main() async throws {
    typealias Plan = OwnerCalendar
    let available = await Plan.available()
    precondition(available)
    let candidates = try await Plan.candidates("９時半から11時\n読書 45分 低\n散歩")
    var free = [Plan.Interval(start: "0800", end: ""), Plan.Interval()]
    var inputs = [Plan.Input(title: "固定", priority: "high"), Plan.Input()]
    candidates.apply(free: &free, inputs: &inputs)
    precondition(free.count == 2 && free[0].start == "0800" && free[1].start == "0930" && free[1].end == "1100")
    precondition(inputs.map(\.title) == ["固定", "読書", "散歩"] && inputs[1].priority == "low")
    let reading = try inputs[1].activity()
    let walk = try inputs[2].activity()
    precondition(reading.Minutes == 45 && inputs[2].minutes.isEmpty && walk.Minutes == 30)
    do { _ = try await Plan.candidates("10:00-09:00"); preconditionFailure("逆転した時間帯を採用しました") } catch {}
    for slot in [Plan.Interval(start: "0900", end: "0800"), .init(start: "", end: "0900")] {
      precondition((try? slot.slot()) == nil)
    }
    let date = stamp(Date().addingTimeInterval(7 * 86400))
    let draft = try await Plan.propose(date: date, free: [.init(start: "0800", end: "1000")],
      inputs: [.init(title: "固定", priority: "high", fixed: .init(start: "0800", end: "0830")),
               .init(title: "調整"), .init(title: "見送り")])
    let initial = Set(draft.Preview.Review.Events.map(\.ID))
    var edits = draft.Preview.Plan.Decisions.filter { $0.Priority != "high" }.map(Plan.Edit.init)
    for i in edits.indices {
      edits[i].selected = edits[i].title == "調整"
      edits[i].time = .init(start: "0900", end: "0945")
    }
    let updated = try await Plan.adjust(draft, edits: edits, initial: initial)
    let events = updated.Preview.Review.Events
    precondition(events.count == 2 && events.first { $0.Title == "固定" }?.When?.Start == 480)
    precondition(events.first { $0.Title == "調整" }?.When?.End == 585)
    let empty = try await Plan.history()
    precondition(empty.isEmpty)
    do { _ = try await Plan.confirm(draft); preconditionFailure("古い案を確定しました") } catch {}
    for _ in 0..<2 {
      let rows = try await Plan.confirm(updated)
      precondition(rows.count == 1 && rows[draft.Key]?.Events.Writes.count == 2)
      precondition(rows[draft.Key]?.Events.Writes.allSatisfy { $0.Outcome == "confirmed" } == true)
    }
    let saved = try await Plan.history()
    precondition(saved.count == 1 && saved[draft.Key]?.retry == false)

    struct Receipt: Decodable { let Outcome: String }
    let task = #"{"Key":"calendar-source-check","Task":{"Title":"片付け","Due":"2032-03-18","ReceiptOnly":true}}"#
    let receipt: Receipt = try await API.request("day/task", body: Data(task.utf8))
    precondition(receipt.Outcome == "confirmed")
    let options = try await Plan.options()
    guard let item = options.first(where: { $0.Title == "片付け" }) else { preconditionFailure() }
    var source = try item.input()
    source.priority = "low"
    let linked = try await Plan.propose(date: date, free: [.init(start: "1400", end: "1600")],
      inputs: [.init(title: "連絡"), source])
    precondition(linked.deletionIDs.isEmpty)
    let ids = Set(linked.Preview.Review.Events.map(\.ID))
    var changes = linked.Preview.Plan.Decisions.map(Plan.Edit.init)
    for i in changes.indices { changes[i].selected = changes[i].title != "片付け" }
    let revised = try await Plan.adjust(linked, edits: changes, initial: ids)
    precondition(revised.deletionIDs == [item.ID])
    for invalid: Set<String> in [[], ["other"], [item.ID, "other"]] {
      do { _ = try await Plan.confirm(revised, approved: invalid); preconditionFailure("未確認の削除") } catch {}
    }
    let before = try await Plan.history()
    let unchanged = try await Plan.options()
    precondition(before.count == 1 && unchanged.contains { $0.ID == item.ID })
    for _ in 0..<2 {
      let result = try await Plan.confirm(revised, approved: [item.ID])
      guard let record = result[revised.Key] else { preconditionFailure() }
      precondition(result.count == 2 && record.Events.deletion(0) == "削除確認済み" && !record.retry)
    }
    let remaining = try await Plan.options()
    precondition(!remaining.contains { $0.ID == item.ID })
  }
}
