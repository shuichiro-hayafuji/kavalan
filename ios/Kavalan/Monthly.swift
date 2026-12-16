import Foundation

enum Monthly {
  static let labels = ["continue": "継続", "once": "単発", "cancelled": "解約済み", "": "保留"]
  struct Session {
    var pending = [CardFile]()
    var cardNote = ""
    var files = [FileAudit]()
    var csv = ""
    var report: Report?
    var drafts = [Draft]()
    var selected: [Draft] { drafts.filter { !$0.selection.isEmpty } }
  }
  #if KAVALAN_SWIFT_CHECK || (DEBUG && targetEnvironment(simulator))
    static let sample = """
      kind,source,id,date,merchant,amount
      card,見本カード,c1,2032-01-31,配信A,945
      card,見本カード,c2,2032-02-29,配信A,945
      card,見本カード,d1,2032-01-10,まとめ請求,420
      card,見本カード,d2,2032-02-10,まとめ請求,420
      card,見本カード,d3,2032-02-10,まとめ請求,420
      bank,見本銀行,b1,2032-01-22,会費B,805
      bank,見本銀行,b2,2032-02-22,会費B,915
      wallet,見本ウォレット,w1,2032-01-21,通信C,1080
      wallet,見本ウォレット,w2,2032-02-21,通信C,1080
      """
  #endif
  struct Origin: Decodable {
    let File, Line: Int
    func label(_ files: [FileAudit]) -> String {
      let name = File > 0 && File <= files.count ? "　" + files[File - 1].name : ""
      return "ファイル" + String(File) + name + " ・ " + String(Line) + "行目"
    }
  }
  struct Evidence: Decodable {
    let Origins: [Origin]?
    let Date: String
    let Amount: Int
  }
  struct RelatedDecision: Decodable {
    let Amount: Int
    let Choice: String
    var description: String {
      let scope = Amount == 0 ? "月に1回" : "月に複数回 ・ " + yen(Amount)
      return scope + "　" + (Monthly.labels[Choice] ?? Choice)
    }
  }
  struct Hint: Decodable {
    let Month, Count, Regular, Total: Int
  }
  struct Candidate: Decodable {
    let Hint: Monthly.Hint?
    let Related: [RelatedDecision]?
    let Key, Kind, Source, Merchant, First, Previous: String
    let History: [Evidence]
    let Matches: [String]?
  }
  struct Report: Decodable {
    let Version, Start, End: String
    let Candidates: [Candidate]?
    let NeedsReview: [Candidate]?
    let Inspected, Ignored: Int
  }
  struct Part: Encodable {
    let Category: String
    let Amount: Int
  }
  struct PartDraft: Identifiable, Equatable {
    let id = UUID()
    var name = "", amount = ""
    var value: Int {
      guard let n = Int(amount), (1...999_999_999).contains(n) else { return 0 }
      return n
    }
  }
  struct Choice: Encodable {
    var Pattern = ""
    var HighMonth = 0, HighTotal = 0
    var Parts: [Part] = []
    let Key, Choice: String
    var First = "", Category = ""
    var Amount = 0, MonthsLater = 0, PaymentDay = 0
    var Distinct = false
  }
  struct Draft: Identifiable {
    let candidate: Candidate
    var id: String { candidate.Key }
    var pattern: String
    var highMonth = 1
    var highTotal = ""
    var selection = ""
    var category, first, amount: String
    var day = ""
    var later = 1
    var distinct = false
    var parts: [PartDraft] = []
    var total: Int { parts.reduce(0) { $0 + $1.value } }
    init(_ c: Candidate) {
      candidate = c
      pattern = c.Hint == nil ? "fixed" : ""
      if let hint = c.Hint {
        highMonth = hint.Month
        highTotal = String(hint.Total)
      }
      category = c.Merchant
      first = c.First
      amount = c.History.last.map { String($0.Amount) } ?? ""
    }
    func checked(_ report: Report) throws -> Choice? {
      guard !selection.isEmpty else { return nil }
      guard candidate.Previous != "continue" else { throw API.Issue("登録済みの予定は継続予定の一覧で変更してください。") }
      var choice = Choice(Key: id, Choice: selection)
      if selection == "once" || selection == "cancelled" { return choice }
      guard selection == "continue", let n = Int(amount), (1...999_999_999).contains(n),
        !category.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
        first.count == 10, first >= report.Start, first <= report.End
      else {
        throw API.Issue(candidate.Merchant + "の初回日、費目、金額を確認してください。")
      }
      guard !pattern.isEmpty else { throw API.Issue("支払いパターンを選んでください。") }
      choice.Pattern = pattern
      if pattern == "semiannual" {
        guard parts.isEmpty, (1...6).contains(highMonth), let total = Int(highTotal),
          total > n, total <= 999_999_999 else { throw API.Issue("増額月の総額は通常月より大きくしてください。") }
        choice.HighMonth = highMonth
        choice.HighTotal = total
      }
      if !parts.isEmpty {
        let names = parts.map { $0.name.lowercased().split(whereSeparator: { $0.isWhitespace }).joined(separator: " ") }
        guard (2...20).contains(parts.count), total == n, parts.allSatisfy({ $0.value > 0 }),
          !names.contains(""), Set(names).count == parts.count
        else { throw API.Issue("サービス名の重複と金額を確認し、内訳の合計を月額に合わせてください。") }
        choice.Parts = parts.map { Part(Category: $0.name, Amount: $0.value) }
      }
      if (candidate.Kind == "bank" || !(candidate.Matches ?? []).isEmpty) && !distinct {
        throw API.Issue(candidate.Merchant + "と登録済みの予定の重複を確認してください。")
      }
      choice.Category = category
      choice.Amount = n
      choice.First = first
      choice.Distinct = distinct
      if candidate.Kind == "card" {
        guard let v = Int(day), (1...31).contains(v) else {
          throw API.Issue(candidate.Source + "の引落日を1〜31で入力してください。")
        }
        choice.PaymentDay = v
        choice.MonthsLater = later
      }
      return choice
    }
  }
  struct Request: Encodable {
    let Version, CSV: String
    let Choices: [Choice]
    var OverlapToken = ""
    var Reuse: [String: String] = [:]
    var Decisions: [FactInput.Decision] = []
    func preview() async throws -> Billing.Review {
      let body = try JSONEncoder().encode(self)
      guard body.count <= 512 * 1024 else { throw API.Issue("対象ファイルを小さくしてください。") }
      return try await API.request("facts/monthly/review", body: body)
    }
  }
  struct CardFiles: Encodable {
    let Version, Service, Source: String
    let Files: [Data]
  }
  struct FileAudit: Decodable {
    struct Omission: Decodable {
      let Reason: String
      let Lines: [Int]
      var lineNumbers: String { Lines.map { String($0) }.joined(separator: "、") }
    }
    var name = ""
    let Rows, Inspected: Int
    let Omissions: [Omission]?
    enum CodingKeys: String, CodingKey { case Rows, Inspected, Omissions }
    var summary: String {
      "全" + String(Rows) + "件 ・ 照合" + String(Inspected) + "件 ・ 除外" + String(Rows - Inspected) + "件"
    }
  }
  struct CardReport: Decodable {
    var Files: [FileAudit]
    let CSV: String
    let Report: Monthly.Report
    let Excluded, Overlaps: Int
  }
  struct CardFile {
    let name: String
    let bytes: Data?
  }
  static func selectedFiles(_ urls: [URL], replacing index: Int?, in previous: [CardFile]) async throws -> [CardFile] {
    guard (1...12).contains(urls.count) else { throw API.Issue("12ファイルまで選べます。") }
    var selected = [CardFile]()
    for url in urls {
      let bytes = try? await Statement.readBytes(url, maximum: 1024 * 1024)
      selected.append(CardFile(name: url.lastPathComponent, bytes: bytes))
    }
    guard let index else { return selected }
    guard previous.indices.contains(index), selected.count == 1 else {
      throw API.Issue("差し替える明細を1つ選んでください。")
    }
    var result = previous
    result[index] = selected[0]
    return result
  }
  static func analyzeCards(_ version: String, _ service: String, _ source: String, _ selection: [CardFile]) async throws -> Session {
    guard (1...12).contains(selection.count) else { throw API.Issue("12ファイルまで選べます。") }
    var files = [Data]()
    for (i, file) in selection.enumerated() {
      guard let data = file.bytes, !data.isEmpty, data.count <= 1024 * 1024 else {
        throw API.Issue("ファイル" + String(i + 1) + "　読み込めません。空でない1 MiB以内の明細を選んでください。")
      }
      files.append(data)
    }
    guard files.reduce(0, { $0 + $1.count }) <= 2 * 1024 * 1024 else {
      throw API.Issue("合計2 MiB以内の明細を選んでください。")
    }
    let encoder = JSONEncoder()
    encoder.outputFormatting = .withoutEscapingSlashes
    let body = try encoder.encode(CardFiles(Version: version, Service: service, Source: source, Files: files))
    var result: CardReport = try await API.request("facts/monthly/card", body: body)
    let rows = result.Files.reduce(0) { $0 + $1.Rows }
    let inspected = result.Files.reduce(0) { $0 + $1.Inspected }
    let excluded = rows - inspected
    let later = excluded - result.Excluded - result.Overlaps
    let note = "\(source)　全\(rows)件 ・ 照合\(inspected)件 ・ 除外\(excluded)件"
      + "（対象外 \(result.Excluded)件 ・ ファイル間の重複 \(result.Overlaps)件 ・ 基準日以後 \(later)件）。請求額の照合や登録は行っていません。"
    guard result.Files.count == selection.count else { throw API.Issue("明細の件数を確認できませんでした。") }
    for i in selection.indices { result.Files[i].name = selection[i].name }
    return Session(cardNote: note, files: result.Files, csv: result.CSV, report: result.Report,
                   drafts: (result.Report.Candidates ?? []).map(Draft.init))
  }
  static func analyze(_ version: String, _ csv: String) async throws -> Report {
    try await API.request(
      "facts/monthly", body: JSONEncoder().encode(["Version": version, "CSV": csv]))
  }
  static func request(_ report: Report, _ csv: String, _ drafts: [Draft]) throws -> Request {
    let picks = try drafts.compactMap { try $0.checked(report) }
    guard (1...100).contains(picks.count) else { throw API.Issue("反映する候補を1〜100件選んでください。") }
    return Request(Version: report.Version, CSV: csv, Choices: picks)
  }
}
