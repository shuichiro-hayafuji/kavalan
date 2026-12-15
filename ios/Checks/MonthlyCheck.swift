import Foundation

@main struct MonthlyCheck {
  static func main() async throws {
    guard CommandLine.arguments.contains("--demo") else { return }
    let initial = try await Cash.load()
    precondition(initial.Version == "demo")
    let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: dir) }
    let bankURL = dir.appendingPathComponent("bank.csv")
    let bankCSV = """
      年月日,お引出し,お預入れ,お取り扱い内容,残高,メモ,ラベル
      2032/1/22,310,,水道,9690,確認用,
      2032/1/25,700,,ＪＣＢ,8990,,
      2032/2/22,330,,水道,8660,,
      2032/2/25,720,,カード引落,7940,,
      """
    try Data(bankCSV.utf8).write(to: bankURL)
    let bankFiles = try await Monthly.selectedFiles([bankURL, bankURL], replacing: nil, in: [])
    let bank = try await Monthly.analyzeCards(initial.Version, "smbc", "main", bankFiles)
    precondition(bank.drafts.count == 1 && bank.drafts[0].candidate.Merchant == "水道")
    precondition(!bank.csv.contains("確認用") && !bank.csv.contains("ＪＣＢ"))
    var water = bank.drafts[0]
    water.selection = "continue"
    do {
      _ = try Monthly.request(bank.report!, bank.csv, [water])
      preconditionFailure()
    } catch is API.Issue {}
    water.distinct = true
    let bankPreview = try await Monthly.request(bank.report!, bank.csv, [water]).preview()
    precondition(bankPreview.Schedule.Lines?.first?.Yen == -330)
    try await FactInput.discard(id: bankPreview.ID)
    let varying = """
      kind,source,id,date,merchant,amount
      bank,main,f1,2031-12-22,会費,310
      bank,main,f2,2032-01-22,会費,700
      bank,main,f3,2032-02-22,会費,310
      """
    let variable = try await Monthly.analyze(initial.Version, varying)
    var fee = Monthly.Draft(variable.Candidates![0])
    precondition(fee.pattern.isEmpty && fee.highMonth == 1 && fee.highTotal == "700")
    fee.selection = "continue"
    fee.distinct = true
    do {
      _ = try Monthly.request(variable, varying, [fee])
      preconditionFailure()
    } catch is API.Issue {}
    fee.pattern = "semiannual"
    fee.highTotal = "820"
    let schedule = try await Monthly.request(variable, varying, [fee]).preview()
    precondition(schedule.Schedule.Lines!.map(\.Yen) == [-310, -310, -310, -310, -820, -310])
    try await FactInput.discard(id: schedule.ID)
    let jan = dir.appendingPathComponent("jan.csv")
    let feb = dir.appendingPathComponent("feb.csv")
    let header = "利用日,データ処理日,利用内容,金額,海外通貨利用金額,換算レート\n"
    try Data((header + "2032/1/22,2032/1/23,見本動画,320,,\n").utf8).write(to: jan)
    try Data((header + "2032/2/22,2032/2/23,見本動画,320,,\n2032/2/24,2032/2/24,見本返金,-5,,").utf8).write(to: feb)
    let broken = dir.appendingPathComponent("broken.csv")
    try Data("private-test".utf8).write(to: broken)
    let first = try await Monthly.selectedFiles([jan, broken, jan], replacing: nil, in: [])
    do {
      _ = try await Monthly.analyzeCards(initial.Version, "amex", "demo", first)
      preconditionFailure("accepted invalid CSV")
    } catch let issue as API.Issue {
      precondition(issue.localizedDescription.hasPrefix("ファイル2　") && !issue.localizedDescription.contains("private-test"))
    }
    try FileManager.default.removeItem(at: jan)
    let retry = try await Monthly.selectedFiles([feb], replacing: 1, in: first)
    let cards = try await Monthly.analyzeCards(initial.Version, "amex", "demo", retry)
    precondition(cards.pending.isEmpty)
    precondition(cards.drafts.count == 1 && cards.drafts[0].candidate.History.count == 2)
    precondition(cards.cardNote.contains("対象外 1件") && cards.cardNote.contains("重複 1件"))
    precondition(cards.cardNote.contains("全4件 ・ 照合2件 ・ 除外2件") && cards.cardNote.contains("基準日以後 0件"))
    precondition(cards.files.map(\.name) == ["jan.csv", "feb.csv", "jan.csv"])
    let history = cards.drafts[0].candidate.History
    precondition(history[0].Origins?.map { $0.label(cards.files) } == [
      "ファイル1　jan.csv ・ 2行目", "ファイル3　jan.csv ・ 2行目"
    ])
    precondition(history[1].Origins?.first?.label(cards.files) == "ファイル2　feb.csv ・ 2行目")
    precondition(cards.files[0].Omissions == nil && cards.files[0].Inspected == 1)
    precondition(cards.files[1].summary == "全2件 ・ 照合1件 ・ 除外1件")
    precondition(cards.files[1].Omissions?.first?.lineNumbers == "3")
    precondition(cards.files[2].Omissions?.first?.Reason == "ファイル1と重複")
    precondition(!cards.csv.contains("見本返金"))
    var cardDraft = cards.drafts[0]
    cardDraft.selection = "continue"
    cardDraft.day = "12"
    let cardReview = try await Monthly.request(cards.report!, cards.csv, [cardDraft]).preview()
    precondition(cardReview.Schedule.Lines?.first?.Payment == "2032-04-12")
    try await FactInput.discard(id: cardReview.ID)
    let empty = try await Monthly.analyze(initial.Version, "")
    precondition((empty.Candidates ?? []).isEmpty)
    do {
      _ = try await Monthly.analyze(initial.Version, Statement.example)
      preconditionFailure()
    } catch let issue as API.Issue { precondition(issue.localizedDescription.contains("1行目")) }
    let csv = Monthly.sample + "\ncard,見本カード,c2,2032-02-29,配信A,945\nbank,見本銀行,b3,2032-03-22,会費B,990"
    let analysis = try await Monthly.analyze(initial.Version, csv)
    precondition(analysis.Inspected == 9 && analysis.Ignored == 2)
    precondition(analysis.NeedsReview?.count == 1)
    let ambiguous = analysis.NeedsReview!.first!
    precondition(ambiguous.First.isEmpty && ambiguous.History.count == 3)
    precondition(ambiguous.History[1].Date == ambiguous.History[2].Date)
    var rows = analysis.Candidates!.map(Monthly.Draft.init)
    precondition(rows.map { $0.candidate.Kind } == ["bank", "card", "wallet"])
    precondition(rows[0].amount == "915" && rows[1].first == "2032-03-31")
    do {
      _ = try Monthly.request(analysis, csv, rows)
      preconditionFailure()
    } catch is API.Issue {}
    rows[0].selection = "once"
    rows[2].selection = "cancelled"
    let classifications = try await Monthly.request(analysis, csv, rows).preview()
    precondition(!classifications.ID.isEmpty && (classifications.Changes ?? []).isEmpty)
    precondition(
      classifications.Before.Forecast.Days!.map(\.Closing)
        == classifications.After.Forecast.Days!.map(\.Closing))
    try await FactInput.discard(id: classifications.ID)
    rows[1].selection = "continue"
    do {
      _ = try Monthly.request(analysis, csv, rows)
      preconditionFailure()
    } catch is API.Issue {}
    rows[1].day = "12"
    rows[1].amount = "960"
    var bundleRows = rows
    bundleRows[1].parts = [.init(name: "A", amount: "500"), .init(name: "B", amount: "461")]
    bundleRows[1].distinct = true
    do {
      _ = try Monthly.request(analysis, csv, bundleRows)
      preconditionFailure()
    } catch is API.Issue {}
    bundleRows[1].parts[1].amount = "460"
    let bundle = try await Monthly.request(analysis, csv, bundleRows).preview()
    precondition(bundle.Schedule.Lines?.count == 12)
    try await FactInput.discard(id: bundle.ID)
    let preview = try await Monthly.request(analysis, csv, rows).preview()
    precondition(bundle.After.Forecast.Days!.map(\.Closing) == preview.After.Forecast.Days!.map(\.Closing))
    let lines = preview.Schedule.Lines!
    precondition(lines.count == 6 && lines[0].Payment == "2032-04-12" && lines[0].Yen == -960)
    precondition(
      preview.After.Forecast.Days!.last!.Closing == initial.Planned.Days.last!.Closing - 5760)
    let token = FactInput.Token(
      ID: preview.ID, Version: preview.Version, OperationID: UUID().uuidString)
    let result = try await FactInput.confirm(token)
    let again = try await FactInput.confirm(token)
    precondition(result.Version == again.Version)
    let saved = try await Monthly.analyze(result.Version, csv)
    let reviewed = saved.Candidates!
    precondition(reviewed.map(\.Previous) == ["once", "continue", "cancelled"])
    let desk: Billing.Desk = try await API.request("schedule")
    precondition(desk.Rules?.count == 1 && desk.Rules?.first?.Yen == -960)
    do {
      _ = try await Monthly.request(analysis, csv, rows).preview()
      preconditionFailure()
    } catch let e as API.Issue { precondition(e.conflict) }
    let other = csv + "\ncard,別カード,x1,2032-01-20,配信A,960\ncard,別カード,x2,2032-02-20,配信A,960"
    let matched = try await Monthly.analyze(result.Version, other)
    var overlap = Monthly.Draft(matched.Candidates!.first { $0.Source == "別カード" }!)
    overlap.selection = "continue"
    overlap.day = "12"
    precondition(overlap.candidate.Matches?.isEmpty == false)
    do {
      _ = try Monthly.request(matched, other, [overlap])
      preconditionFailure()
    } catch is API.Issue {}
    overlap.distinct = true
    let separate = try await Monthly.request(matched, other, [overlap]).preview()
    precondition(!separate.ID.isEmpty)
    try await FactInput.discard(id: separate.ID)
    overlap.parts = [.init(name: "配信A", amount: "500"), .init(name: "B", amount: "460")]
    var check = try Monthly.request(matched, other, [overlap])
    let blocked = try await check.preview()
    precondition(blocked.ID.isEmpty && blocked.Overlap?.Reasons.count == 1)
    check.OverlapToken = blocked.Overlap!.Token
    let accepted = try await check.preview()
    precondition(!accepted.ID.isEmpty && accepted.Overlap == nil)
    try await FactInput.discard(id: accepted.ID)
    let combinedCSV = csv + "\ncard,見本カード,m1,2032-01-31,合算D,1160\ncard,見本カード,m2,2032-02-29,合算D,1160"
    let combined = try await Monthly.analyze(result.Version, combinedCSV)
    var group = Monthly.Draft(combined.Candidates!.first { $0.Merchant == "合算D" }!)
    group.selection = "continue"
    group.day = "12"
    group.parts = [.init(name: "別名", amount: "960"), .init(name: "新規", amount: "200")]
    var reuse = try Monthly.request(combined, combinedCSV, [group])
    let hold = try await reuse.preview()
    precondition(hold.ID.isEmpty && hold.Overlap?.Options?.count == 1)
    let option = hold.Overlap!.Options![0]
    reuse.OverlapToken = hold.Overlap!.Token
    reuse.Reuse = [option.Part: option.Rule]
    let partial = try await reuse.preview()
    precondition(partial.Reused == [option] && partial.Changes?.count == 6)
    precondition(partial.After.Forecast.Days!.last!.Closing == partial.Before.Forecast.Days!.last!.Closing - 1200)
    try await FactInput.discard(id: partial.ID)
    let splitCSV = csv + "\ncard,見本カード,s1,2032-01-19,配信A,790\ncard,見本カード,s2,2032-02-19,配信A,790"
    let split = try await Monthly.analyze(result.Version, splitCSV)
    let relatedCards = (split.Candidates ?? []).filter { $0.Merchant == "配信A" }
    precondition(relatedCards.count == 2)
    for item in relatedCards {
      precondition(item.Previous.isEmpty && item.Related?.first?.description == "月に1回　継続")
      precondition(item.Matches?.count == 1)
      var duplicate = Monthly.Draft(item)
      duplicate.day = "12"
      duplicate.selection = "continue"
      do {
        _ = try Monthly.request(split, splitCSV, [duplicate])
        preconditionFailure()
      } catch is API.Issue {}
    }
    let acceptedBundle = try await reuse.preview()
    let savedBundle = try await FactInput.confirm(
      .init(ID: acceptedBundle.ID, Version: acceptedBundle.Version, OperationID: UUID().uuidString))
    let updated: Billing.Desk = try await API.request("schedule")
    precondition(updated.Version == savedBundle.Version && updated.Bundles?.count == 1)
    let summary = updated.Bundles![0]
    precondition(summary.Original == 1160 && summary.Name == "合算D")
    precondition(summary.Members.first?.Reused == true && summary.Members.first?.Original == "別名")
    precondition(summary.Months?.count == 6 && summary.Months?.last?.Delta == 0)
    print("Monthly checks passed")
  }
}
