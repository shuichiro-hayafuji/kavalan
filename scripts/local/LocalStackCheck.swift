import Foundation

@main struct LocalStackCheck {
  static func main() async {
    do {
      guard API.origin == "https://127.0.0.1:19443" else { exit(1) }
      let update = CommandLine.arguments.last == "update"
      let row = try await API.read("2032-02-14")
      guard row.Revision == (update ? 1 : 2), row.Grams == (update ? 54000 : 54100) else { exit(1) }
      if update {
        try await API.save(Change(Date: row.Date, OriginalDate: row.Date, Revision: row.Revision, Grams: 54100, Photo: nil))
      }
      print("Simulator OK")
    } catch {
      print(error.localizedDescription)
      exit(1)
    }
  }
}
