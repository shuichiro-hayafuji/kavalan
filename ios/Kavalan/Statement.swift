import Foundation

struct PreviousImport: Decodable {
  let Confirmed: String
  let Selected: Int
  var summary: String {
    let parser = ISO8601DateFormatter()
    parser.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "ja_JP")
    formatter.timeZone = TimeZone(identifier: "Asia/Tokyo")
    formatter.dateFormat = "yyyy/MM/dd HH:mm"
    let date =
      (parser.date(from: Confirmed) ?? ISO8601DateFormatter().date(from: Confirmed)).map {
        formatter.string(from: $0)
      } ?? Confirmed
    return "このファイルの前回の反映　" + date + "（日本時間）・選択 " + String(Selected) + "件"
  }
}
struct Statement: Decodable {
  let StatementKey: String?
  let LastImport: PreviousImport?
  let Version, AsOf, BasisDate: String
  let Rows: [FactInput.Row]
  let Lines: [Int]
  let Income, Expense, Unknown: Int
  static let statuses = ["new", "updated", "registered", "review"]
  static let labels = ["new": "新規", "updated": "更新", "registered": "登録済み", "review": "要確認"]
  #if KAVALAN_SWIFT_CHECK || (DEBUG && targetEnvironment(simulator))
    static let example = """
      kind,source,id,date,yen,category,confidence,included
      bank,見本銀行,one,2032-04-16,5600,返金,confirmed,false
      card_payment,見本カード,two,2032-04-20,-3210,カード引落,estimated,false
      bank,見本銀行,,2032-04-22,-7600,IDなし,confirmed,false
      """
  #endif
  static let limit = 256 * 1024
  static func read(_ url: URL, maximum: Int = limit) async throws -> String {
    let data = try await readBytes(url, maximum: maximum)
    guard let text = String(data: data, encoding: .utf8) else {
      throw API.Issue("UTF-8のファイルを指定してください。")
    }
    return text
  }
  static func readBytes(_ url: URL, maximum: Int) async throws -> Data {
    guard url.isFileURL else { throw API.Issue("ファイルを選んでください。") }
    let scoped = url.startAccessingSecurityScopedResource()
    defer { if scoped { url.stopAccessingSecurityScopedResource() } }
    guard try url.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile == true else {
      throw API.Issue("通常のファイルを選んでください。")
    }
    let handle = try FileHandle(forReadingFrom: url)
    defer { try? handle.close() }
    var data = Data()
    while let part = try handle.read(upToCount: maximum + 1 - data.count), !part.isEmpty {
      data.append(part)
      guard data.count <= maximum else {
        throw API.Issue(String(maximum / 1024) + " KiBを超えています。ファイルを分けてください。")
      }
    }
    return data
  }
  static func parse(_ version: String, _ csv: String) async throws -> Statement {
    let result: Statement = try await API.request(
      "facts/csv", body: JSONEncoder().encode(["Version": version, "CSV": csv]))
    guard result.Rows.count == result.Lines.count, result.Version == version else {
      throw API.Issue("明細を読み直してください。")
    }
    return result
  }
  func available(_ index: Int) -> Bool {
    Rows[index].Status != "registered" && !Rows[index].Candidate.Fact.ID.isEmpty
  }
  func needsChoice(_ i: Int) -> Bool {
    let row = Rows[i].Candidate
    return available(i) && !AsOf.isEmpty && row.Fact.Date == BasisDate
      && row.Fact.Confidence == "confirmed" && row.Evidence.Source.hasPrefix("bank/")
  }
  func preview(
    _ selected: Set<Int>, distinct: Set<Int>, basisChoices: [Int: String] = [:],
    decisions: [FactInput.Decision] = []
  )
    async throws -> FactInput.Review
  {
    guard !selected.isEmpty else { throw API.Issue("反映する行を選んでください。") }
    let rows = try selected.sorted().map { index -> FactInput.Candidate in
      guard Rows.indices.contains(index), available(index) else {
        throw API.Issue("登録済み、または取引IDがありません。")
      }
      var row = Rows[index].Candidate
      if needsChoice(index) {
        guard let choice = basisChoices[index], choice == "included" || choice == "pending" else {
          throw API.Issue(String(Lines[index]) + "行目が基準残高に含まれるか選んでください。")
        }
        row.BasisChoice = choice
        row.Evidence.Included = choice == "included"
      }
      row.Select = true
      row.Distinct = distinct.contains(index)
      if Rows[index].Status == "review" && !row.Distinct {
        throw API.Issue(String(Lines[index]) + "行目の重複を確認してください。")
      }
      return row
    }
    let body = try JSONEncoder().encode(
      FactInput.Intake(
        Version: Version, Rows: rows, Decisions: decisions, StatementKey: StatementKey))
    guard body.count <= 512 * 1024 else { throw API.Issue("選択した行が多すぎます。数回に分けてください。") }
    return try await API.request("facts/review", body: body)
  }
}

struct WeeklyStatement: Decodable {
  struct Acquisition: Codable {
    let ID, Service, Alias, From, Through, Started, Finished, Outcome, Digest: String
    let Saved: String?

    var serviceName: String {
      ["smbc": "三井住友銀行", "myjcb": "MyJCB", "amex": "アメックス"][Service] ?? "取得元不明"
    }
    var startedInJapan: String { japan(Started) }
    var savedInJapan: String? { Saved.map(japan) }
    var finishedInJapan: String { japan(Finished) }
    private func japan(_ stamp: String) -> String {
      let parser = ISO8601DateFormatter()
      parser.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
      guard let date = parser.date(from: stamp) ?? ISO8601DateFormatter().date(from: stamp)
      else { return stamp }
      let f = DateFormatter()
      f.locale = Locale(identifier: "ja_JP")
      f.timeZone = TimeZone(identifier: "Asia/Tokyo")
      f.dateFormat = "yyyy/M/d HH:mm"
      return f.string(from: date)
    }
    var status: String {
      switch Outcome {
      case "locked": return "端末ロックのため認証前に停止しました。"
      case "auth_required": return "追加認証が必要です。"
      case "auth_failed": return "認証に失敗しました。"
      case "save_failed": return "認証後に保存できませんでした。"
      case "invalid_file": return "認証後に新しいファイルを確認できませんでした。"
      case "saved": return "認証・保存・受け渡し済み"
      default: return "取得状態を確認できません。"
      }
    }
  }
  struct Payload: Codable {
    let Report: Acquisition
    let CSV: String
  }
  private struct Request: Encodable {
    let Version: String
    let Transfer: Payload
  }
  let Report: Acquisition
  struct CardInvoice: Decodable {
    struct Target: Decodable {
      let Card: String
      let New, ExistingMonth: Bool
    }
    let Targets: [Target]
    let StatementKey: String?
    let LastImport: PreviousImport?
    let Preferred: String
    let Service: String
    let ScreenVerified: Bool
    let SkipCount, SkipYen, MissingUse, MissingAmount, Changed: Int
    let PendingPayment: Int?
    let Card, Payment: String
    let Amount, Count, Refunds, PriorPayments: Int
  }
  let Invoice: CardInvoice?
  let Batch: Statement?

  static func open(_ url: URL, version: String) async throws -> Self {
    guard url.pathExtension.lowercased() == "statement" else {
      throw API.Issue("取得結果（.statement）を選んでください。")
    }
    let data = try await Statement.read(url, maximum: 512 * 1024)
    guard let transfer = try? JSONDecoder().decode(Payload.self, from: Data(data.utf8)) else {
      throw API.Issue("取得結果の形式を確認してください。")
    }
    return try await preview(transfer, version: version)
  }
  static func preview(_ transfer: Payload, version: String) async throws -> Self {
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.withoutEscapingSlashes]
    let body = try encoder.encode(Request(Version: version, Transfer: transfer))
    guard body.count <= 512 * 1024 else { throw API.Issue("送信できるサイズを超えています。対象期間を短くしてください。") }
    let value: Self = try await API.request("facts/statement", body: body)
    guard value.Report.ID == transfer.Report.ID, value.Report.Outcome == transfer.Report.Outcome,
      (value.Batch != nil || value.Invoice != nil) == (value.Report.Outcome == "saved"),
      value.Batch == nil || value.Invoice == nil
    else { throw API.Issue("取得結果を読み直してください。") }
    if let batch = value.Batch {
      guard batch.Version == version, !batch.Rows.isEmpty, batch.Rows.count == batch.Lines.count
      else { throw API.Issue("最新の記録で明細を読み直してください。") }
    }
    return value
  }
}
