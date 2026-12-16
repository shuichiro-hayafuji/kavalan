import Foundation

@main struct LocalStackCheck {
  struct Summary: Decodable {
    struct Entry: Decodable { let Date: String; let Grams: Int }
    let Days: [Entry]
  }

  struct Week: Decodable {
    let Revision, Weights, Average, Planned: Int
    let Reflection: String
  }

  struct Note: Encodable {
    let Date, OperationID, Reflection: String
    let Revision: Int
  }

  static func verifyInput(_ day: Day) async throws {
    let text = "2032年2月18日に交通費を700円支払い\n\n2032年2月20日の給与は額面1000円"
    let list = try await FactInput.extract(text)
    guard list.Version == day.Version, list.Groups.count == 2,
      list.Groups[0].Line == 1, list.Groups[0].Choices?.count == 1,
      let choice = list.Groups[0].Choices?.first?.Candidate, !choice.Select,
      choice.Fact.Date == "2032-02-18", choice.Fact.Yen == -700,
      choice.Fact.Confidence == "estimated",
      list.Groups[1].Line == 3, !list.Groups[1].Problem.isEmpty,
      list.Groups[1].Choices?.isEmpty != false
    else { throw API.Issue("入出金の候補が一致しません") }
    let before = try await API.read(day.Date)
    guard before.Revision == day.Revision, before.Version == day.Version else { exit(1) }
    let note = Note(Date: day.Date, OperationID: "local-reflection", Reflection: "振り返りの試験", Revision: day.Revision)
    let data = try JSONEncoder().encode(note)
    for _ in 0..<2 {
      let saved: Week = try await API.request("week/reflection", body: data)
      guard saved.Revision == day.Revision + 1, saved.Reflection == note.Reflection,
        saved.Weights == 1, saved.Average == day.Grams, saved.Planned == 0
      else { throw API.Issue("週の記録が一致しません") }
    }
  }

  static func denied() async throws {
    let url = URL(string: API.origin + "/v1/day?date=2032-02-14")!
    let (_, response) = try await API.data(for: URLRequest(url: url))
    guard (response as? HTTPURLResponse)?.statusCode == 401 else { exit(1) }
  }

  static func main() async {
    do {
      guard API.origin == "https://127.0.0.1:19443" else { exit(1) }
      let update = CommandLine.arguments.last == "update"
      try await denied()
      do {
        try await OwnerLogin.login("other")
        exit(1)
      } catch URLError.badServerResponse {}
      try await denied()
      try await OwnerLogin.login("owner")
      if !update {
        try await Task.sleep(for: .milliseconds(4500))
        try await denied()
        try await OwnerLogin.login("owner")
      }
      let row = try await API.read("2032-02-14")
      guard row.Revision == (update ? 1 : 2), row.Grams == (update ? 54000 : 54100) else { exit(1) }
      if update {
        try await API.save(Change(Date: row.Date, OriginalDate: row.Date, Revision: row.Revision, Grams: 54100, Photo: nil))
      }
      try await OwnerLogin.logout()
      try await denied()
      try await OwnerLogin.login("owner")
      let latest = try await API.read(row.Date)
      guard latest.Revision == 2 && latest.Grams == 54100 else { exit(1) }
      let weekly: Summary = try await API.request("health?date=" + row.Date)
      guard weekly.Days.first(where: { $0.Date == row.Date })?.Grams == latest.Grams else { exit(1) }
      if !update { try await verifyInput(latest) }
      print("Simulator OK")
    } catch {
      print(error.localizedDescription)
      exit(1)
    }
  }
}
