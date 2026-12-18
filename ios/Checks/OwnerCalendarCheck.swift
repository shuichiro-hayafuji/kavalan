import Foundation

@main struct OwnerCalendarCheck {
  static func main() async throws {
    typealias Plan = OwnerCalendar
    let available = await Plan.available()
    precondition(available)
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
  }
}
