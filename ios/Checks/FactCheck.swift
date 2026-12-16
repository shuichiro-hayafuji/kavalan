import Foundation

@main struct FactCheck {
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let first = try await Cash.load()
    precondition(first.Version == "demo")
    let pending: FactInput.PendingFacts = try await API.request("facts/pending")
    let id = first.Entries.compactMap(\.PendingID).first!
    let target = FactInput.PendingTarget(id: id, version: first.Version)
    let original = try pending.selected(target)
    precondition(original.Before?.ID == "pending" && !original.Candidate.Select)
    let key = original.PendingKey!
    let chatRow = try pending.selected(.init(id: key, version: first.Version, fromChat: true))
    precondition(chatRow.Before?.ID == id && !chatRow.Candidate.Select)
    for bad in [
      FactInput.PendingTarget(id: id, version: first.Version, fromChat: true),
      FactInput.PendingTarget(id: key, version: "stale", fromChat: true),
      FactInput.PendingTarget(id: id, version: "stale"),
      FactInput.PendingTarget(id: "unrelated", version: first.Version)
    ] {
      do {
        _ = try pending.selected(bad)
        preconditionFailure()
      } catch is API.Issue {}
    }
    do {
      let duplicate = FactInput.PendingFacts(Version: first.Version, Rows: [original, original])
      _ = try duplicate.selected(target)
      preconditionFailure()
    } catch is API.Issue {}
    let candidate = try await FactInput.balanceCandidate(
      "3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ", version: first.Version)
    precondition(
      candidate.Yen == 12345 && candidate.Source == "銀行アプリ"
        && candidate.AsOf == "2032-03-27T10:20:00+09:00")
    do {
      _ = try await FactInput.balanceCandidate("3月27日の残高は12,345円、取得元：銀行アプリ", version: first.Version)
      preconditionFailure("時刻不足")
    } catch is API.Issue {}
    let explanation = "\r\n3月27日の固定費を翌月10日に変更\r\n　\r副業で8000円入金\n"
    let spaced = try await FactInput.extract(explanation)
    precondition(spaced.Groups.map(\.Line) == [2, 4])
    let lines = FactInput.sourceLines(explanation)
    precondition(lines[spaced.Groups[1].Line - 1] == "副業で8000円入金")
    let batch = try await FactInput.extract(
      "3月27日の固定費を翌月10日に変更\n副業で8000円入金\n4月3日に交通費を2400円支払い\n固定費を5月1日に移動\n未解決")
    precondition(batch.Groups[3].Choices?.count == 6 && !batch.Groups[4].Problem.isEmpty)
    var rows = batch.Groups.prefix(3).map { FactInput.Draft($0.Choices![0]) }
    rows[0].value.Select = true
    rows[1].value.Select = true
    precondition(rows[1].value.Fact.Confidence == "unknown" && rows[1].value.Fact.Date.isEmpty)
    let trial = try await FactInput.review(batch.Version, rows)
    precondition(
      !trial.ID.isEmpty && trial.Rows?.count == 2 && trial.dates == ["2032-03-27", "2032-04-10"])
    precondition(
      trial.Before.closing("2032-03-27") != trial.After.closing("2032-03-27")
        && trial.Before.closing("2032-04-10") == trial.After.closing("2032-04-10"))
    precondition(trial.Before.Unknown?.count == 1 && trial.After.Unknown?.count == 2)
    precondition(trial.After.Unknown?.Income == 2 && trial.After.Unknown?.Undated == 2)
    try await FactInput.discard(trial)
    let old = FactInput.Token(ID: trial.ID, Version: trial.Version, OperationID: "discard")
    do {
      _ = try await FactInput.confirm(old)
      preconditionFailure()
    } catch is API.Issue {}
    let same = try await Cash.load()
    precondition(same.Version == first.Version)
    var pendingDebit = rows[0]
    pendingDebit.value.Fact.Confidence = "unknown"
    let removal = try await FactInput.review(batch.Version, [pendingDebit])
    let previous = removal.Rows!.first!.Before!
    precondition(removal.Rows?.first?.RemovalImpact == -previous.Yen!)
    precondition(removal.Rows?.first?.RemovalReason == "確認待ち")
    precondition(removal.Rows?.first?.NewlyCounted == nil)
    precondition(removal.dates == ["2032-03-27", "2032-04-10"])
    try await FactInput.discard(removal)
    rows[2].value.Select = true
    rows[2].amount = "2100"
    rows[2].value.Fact.Confidence = "confirmed"
    let review = try await FactInput.review(batch.Version, rows)
    let token = FactInput.Token(
      ID: review.ID, Version: review.Version, OperationID: UUID().uuidString)
    let result = try await FactInput.confirm(token)
    let retry = try await FactInput.confirm(token)
    precondition(result.Count == 3 && result.Version == retry.Version)
    precondition(review.After.firstIncrease(from: review.Before)?.extra == 2100)
    precondition(review.After.firstIncrease(from: review.Before)?.date == "2032-04-10")
    precondition(retry.Current.Forecast.Days?.last?.Cumulative == 7300)
    precondition(review.Before.WithoutIncome?.Total == 395700)
    precondition(review.After.WithoutIncome?.Total == 397800)
    precondition(result.Current.WithoutIncome?.Total == review.After.WithoutIncome?.Total)
    precondition(retry.Current.WithoutIncome?.FirstDeadline == "2032-04-10")
    precondition(retry.Current.WithoutIncome?.Total == result.Current.WithoutIncome?.Total)
    precondition(result.Current.Unknown?.count == 2 && retry.Current.Unknown?.Undated == 2)
    let after = try await Cash.load()
    precondition(after.Planned.Days.map(\.Closing) == review.After.Forecast.Days?.map(\.Closing))
    precondition(
      after.included("2032-03-27", false).isEmpty && after.included("2032-04-10", false).count == 1
        && after.excluded(true).contains { $0.Category == "副業" })
    let repeatInput = try await FactInput.extract("4月3日に交通費を2100円支払い")
    var dup = FactInput.Draft(repeatInput.Groups[0].Choices![0])
    dup.value.Select = true
    let blocked = try await FactInput.review(after.Version, [dup])
    precondition(blocked.ID.isEmpty && blocked.Rows![0].Status == "review")
    let basis: FactInput.Basis = try await API.request("basis")
    let date = ISO8601DateFormatter().date(from: "2032-04-02T20:00:00Z")!
    precondition(FactInput.format(date).hasPrefix("2032-04-03"))
    do {
      _ = try await FactInput.rebase(basis, date, "42000", "テスト", [:])
      preconditionFailure()
    } catch is API.Issue {}
    let item = basis.on("2032-04-03")[0]
    let changed = try await FactInput.rebase(basis, date, "42000", "テスト", [item.ID: "included"])
    precondition(
      changed.AfterBalance?.AsOf == "2032-04-03T05:00:00+09:00"
        && changed.AfterBalance?.Yen == 42000)
    let saved = try await FactInput.confirm(
      .init(ID: changed.ID, Version: changed.Version, OperationID: UUID().uuidString))
    let rebased = try await Cash.load()
    precondition(
      rebased.start == "2032-04-03" && rebased.Required.Days[0].Closing == 42000
        && rebased.Version == saved.Version)
    let latest: FactInput.Basis = try await API.request("basis")
    let april = ISO8601DateFormatter().date(from: "2032-04-15T12:00:00+09:00")!
    let extended = try await FactInput.rebase(latest, april, "41000", "テスト", [:])
    precondition(extended.Extension?.End == "2032-10-14")
    precondition(extended.Extension?.BudgetGaps?.count == 3)
    let receipt = try await FactInput.confirm(
      .init(ID: extended.ID, Version: extended.Version, OperationID: UUID().uuidString))
    precondition(receipt.BudgetGaps == extended.Extension?.BudgetGaps)
    let six = try await Cash.load()
    precondition(six.Required.Days.last?.Date == "2032-10-14")
    precondition(six.BudgetGaps?.first?.Start == "2032-09-15")
    print("facts OK")
  }
}
