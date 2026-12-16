import Foundation

@main struct LocalStackCheck {
  struct Summary: Decodable {
    struct Entry: Decodable { let Date: String; let Grams: Int }
    let Days: [Entry]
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
        try await LocalLogin.login("other")
        exit(1)
      } catch URLError.badServerResponse {}
      try await denied()
      try await LocalLogin.login("owner")
      if !update {
        try await Task.sleep(for: .milliseconds(4500))
        try await denied()
        try await LocalLogin.login("owner")
      }
      let row = try await API.read("2032-02-14")
      guard row.Revision == (update ? 1 : 2), row.Grams == (update ? 54000 : 54100) else { exit(1) }
      if update {
        try await API.save(Change(Date: row.Date, OriginalDate: row.Date, Revision: row.Revision, Grams: 54100, Photo: nil))
      }
      try await LocalLogin.logout()
      try await denied()
      try await LocalLogin.login("owner")
      let latest = try await API.read(row.Date)
      guard latest.Revision == 2 && latest.Grams == 54100 else { exit(1) }
      let weekly: Summary = try await API.request("health?date=" + row.Date)
      guard weekly.Days.first(where: { $0.Date == row.Date })?.Grams == latest.Grams else { exit(1) }
      print("Simulator OK")
    } catch {
      print(error.localizedDescription)
      exit(1)
    }
  }
}
