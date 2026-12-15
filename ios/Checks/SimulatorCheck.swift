import Foundation

@main struct SimulatorCheck {
  static func main() async throws {
    guard let code = ProcessInfo.processInfo.environment["KAVALAN_CHECK_CODE"] else {
      fatalError("接続テスト用のコードが必要です。")
    }
    let connected = try await BudgetChat.usesPlan()
    precondition(connected)
    do {
      _ = try await BudgetChat().ask("test")
      fatalError("未接続の相談が通りました。")
    } catch is API.Issue {}
    let grant = try await BudgetChat.connect(code)
    do {
      _ = try await BudgetChat.connect(code)
      fatalError("使用済みのコードが通りました。")
    } catch is API.Issue {}
    let first = try await BudgetChat().ask("test", grant: grant)
    let second = try await first.ask("again", grant: grant)
    precondition(first.last?.Text == "ok" && second.id == first.id && second.revision == 2)
  }
}
