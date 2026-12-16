import Foundation

@main struct DiaryCheck {
  struct Week: Decodable {
    struct Entry: Decodable {
      let Date: String
      let Grams: Int
    }
    let Days: [Entry]
    let Average, Count: Int
  }

  static func main() async throws {
    var previews: [Data] = []
    finishCapture(nil) { previews.append($0) }
    precondition(previews.isEmpty)
    finishCapture(Data([1])) { previews.append($0) }
    precondition(previews == [Data([1])])

    for (start, end) in [
      ("2031-12-29", "2032-01-05"), ("2032-02-29", "2032-03-07"),
      ("2032-03-12", "2032-03-19"), ("2032-11-05", "2032-11-12"),
    ] {
      let date = diaryDate(start)!
      let next = adjacentWeek(date, offset: 1)!
      precondition(stamp(next) == end && stamp(adjacentWeek(next, offset: -1)!) == start)
    }
    precondition(diaryDate("2031-02-29") == nil && diaryDate("2032-2-3") == nil)
    precondition(adjacentWeek(diaryDate("9998-12-31")!, offset: 1) == nil)
    let sunday = "2032-02-29"
    let monday = "2032-03-01"
    func week(_ key: String) async throws -> Week {
      try await API.request("health?date=" + key)
    }
    let original = try await API.read(sunday)
    try await API.save(Change(Date: sunday, OriginalDate: "", Revision: original.Revision, Grams: 62000, Photo: nil))
    let previous = try await week(sunday)
    let selected = previous.Days.last!
    precondition(selected.Date == sunday && previous.Average == selected.Grams)
    let day = try await API.read(stamp(diaryDate(selected.Date)!))
    try await API.save(Change(Date: monday, OriginalDate: day.Date, Revision: day.Revision, Grams: 63100, Photo: nil))
    let corrected = try await week(monday)
    let cleared = try await week(sunday)
    precondition(cleared.Count == 0 && cleared.Average == 0 && cleared.Days.last?.Grams == 0)
    precondition(corrected.Count == 1 && corrected.Average == 63100 && corrected.Days.first?.Date == monday)
  }
}
