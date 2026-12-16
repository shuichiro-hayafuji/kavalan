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
    if CommandLine.arguments.contains("--facts") {
      do {
        _ = try await BudgetChat.connect(code)
        fatalError("入力支援用のコードが予算相談に使えました。")
      } catch is API.Issue {}
      let facts = try await BudgetChat.connect(code, forFacts: true)
      do {
        _ = try await BudgetChat().ask("test", grant: facts)
        fatalError("入力支援の接続で予算相談ができました。")
      } catch is API.Issue {}
      let batch = try await FactInput.extract("教材費を支払い", grant: facts)
      precondition(batch.Groups.first?.Problem == "金額を確認してください。")
      let rule = try await FactInput.recurring(
        "毎月20日に口座から教材費を2,400円支払っています。4月と8月は6,000円増額です。", version: "v", grant: facts)
      precondition(
        rule.Question.isEmpty && rule.Yen == -2400 && rule.ByMonth == ["4": -8400, "8": -8400])
      let balance = try await FactInput.balanceCandidate(
        "銀行アプリの残高は12,345円でした。3月27日10:20に確認しました。", version: "v", grant: facts)
      precondition(
        balance.AsOf == "2031-03-27T10:20:00+09:00" && balance.Yen == 12345
          && balance.Source == "銀行アプリ")
      return
    }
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
