import Foundation

enum FactInput {
  static func sourceLines(_ text: String) -> [String] {
    text.replacingOccurrences(of: "\r\n", with: "\n")
      .replacingOccurrences(of: "\r", with: "\n").components(separatedBy: "\n")
  }

  struct Event: Codable {
    let ID: String
    var Category, Date, Confidence: String
    var Yen: Int?
    var label: String {
      let amount = Yen.map { ($0 > 0 ? "+" : "") + yen($0) } ?? "金額未確認"
      let level = Confidence == "confirmed" ? "確定" : Confidence == "estimated" ? "見込み" : "未確認"
      return (Date.isEmpty ? "日付未確認" : Date) + "　" + Category + "　" + amount + " ・ " + level
    }
  }
  struct Evidence: Codable {
    var Source: String
    var Included: Bool
  }
  struct Candidate: Codable {
    var Fact: Event
    var Evidence: Evidence
    var Select, Distinct: Bool
    var IncomeToken: String?
    var BasisChoice: String?
  }
  struct IncomeMatch: Decodable {
    let Yen, Delta: Int
    let Included, Linked: Bool
  }
  struct Row: Decodable {
    var PendingKey: String?
    var RecurringIncome: [IncomeMatch]?
    let Status: String
    let Before: Event?
    var BeforeEvidence: Evidence?
    var choiceLabel: String {
      guard let before = Before else { return "別の予定として追加　" + Candidate.Fact.label }
      if !before.Date.isEmpty && !Candidate.Fact.Date.isEmpty && before.Date != Candidate.Fact.Date {
        return before.label + " → " + Candidate.Fact.Date
      }
      guard before.Date.isEmpty || before.Yen == nil else {
        return (before.Confidence == "estimated" ? "見込みを更新　" : "") + before.label
      }
      let source = BeforeEvidence?.Source ?? ""
      let action = before.Date.isEmpty ? "日付未定の予定に補う　" : "金額未定の予定に補う　"
      return action + before.label + (source.isEmpty ? "" : " ・ " + source)
    }
    let AmountDelta, NewlyCounted, RemovalImpact: Int?
    let RemovalReason: String?
    let Candidate: Candidate
    let Matches: [String]?
  }
  struct PayCorrection: Decodable, Identifiable {
    let Key, Use, Payment: String
    let Before, Amount: Int
    var id: String { Key }
  }
  struct Group: Decodable {
    let Recurring: [PayCorrection]?
    var needsChoice: Bool { (Choices?.count ?? 0) > 1 || !(Recurring ?? []).isEmpty }
    let Line: Int
    let Choices: [Row]?
    let Problem: String
  }
  struct PendingTarget: Identifiable {
    let id, version: String
    var fromChat = false
    var origin: String { fromChat ? "相談" : "資金繰り" }
    var conflict: API.Issue {
      API.Issue(fromChat ? "予定が変わりました。質問を再送して最新の予定を確認してください。" : "予定が変わりました。資金繰りから選び直してください。", conflict: true)
    }
  }
  struct PendingFacts: Decodable {
    let Version: String
    let Rows: [Row]
    func selected(_ target: PendingTarget) throws -> Row {
      let matches = Rows.filter { row in
        let id = row.Candidate.Fact.ID
        return !id.isEmpty && row.Before?.ID == id && (target.fromChat ? row.PendingKey == target.id : id == target.id)
      }
      guard !target.id.isEmpty, Version == target.version, matches.count == 1,
        let row = matches.first, !row.Candidate.Select
      else { throw target.conflict }
      return row
    }
  }
  struct Batch: Decodable {
    let Version, AsOf: String
    let Groups: [Group]
  }
  struct Draft: Identifiable {
    let id = UUID()
    var sourceLine: String?
    let before: Event?
    var value: Candidate
    var amount: String
    var income: Bool
    var duplicate: Bool
    var recurring: [IncomeMatch]
    var otherMatches: Bool
    init(_ row: Row) {
      before = row.Before
      value = row.Candidate
      amount = row.Candidate.Fact.Yen.map { String($0.magnitude) } ?? ""
      income = (row.Candidate.Fact.Yen ?? -1) > 0
      recurring = row.RecurringIncome ?? []
      otherMatches = (row.Matches?.count ?? 0) > recurring.count
      duplicate = !(row.Matches ?? []).isEmpty
    }
    func checked() throws -> Candidate {
      var c = value
      guard !c.Fact.Category.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
        !c.Evidence.Source.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
      else { throw API.Issue("費目と根拠を入力してください。") }
      if amount.isEmpty {
        c.Fact.Yen = nil
      } else {
        guard let n = Int(amount), n > 0, n <= 999_999_999, amount.allSatisfy({ $0.isNumber })
        else { throw API.Issue("金額は1〜999999999円の整数で入力してください。") }
        c.Fact.Yen = income ? n : -n
      }
      if c.Fact.Confidence != "unknown" && (c.Fact.Date.isEmpty || c.Fact.Yen == nil) {
        throw API.Issue("日付か金額がない予定は「未確認」を選んでください。")
      }
      return c
    }
  }
  struct Balance: Codable {
    let AsOf, Source: String
    let Yen: Int
  }
  struct Item: Decodable {
    let ID, Category, Date, Confidence: String
    let Yen: Int?
    let Linked: Bool
    let Evidence: Evidence
    var balanceStatus: String {
      if Evidence.Included { return "反映済み・二重に計上しません" }
      switch Confidence {
      case "confirmed": return "確定・これからの入出金に含めます"
      case "estimated": return "見込み・これからの入出金に含めます"
      default: return "未確認・試算対象外"
      }
    }
  }
  struct Basis: Decodable {
    let Version, Start, End: String
    let Balance: Balance
    let Items: [Item]?
    func on(_ date: String) -> [Item] {
      (Items ?? []).filter { !$0.Linked && $0.Date == date && $0.Confidence == "confirmed" }
    }
  }
  struct Extension: Decodable {
    let Start, End: String
    let Items: [Item]?
    let BudgetGaps: [Cash.BudgetGap]?
  }
  struct Rebase: Encodable {
    let SixPeriods: Bool
    var Decisions: [Decision] = []
    let Version: String
    let Balance: Balance
    let Status: [String: String]
  }
  struct Pair: Decodable {
    let CSV, Scheduled: Event
    let CSVSource: String
    let CanLink: Bool
    func decision(_ choice: String) -> Decision {
      Decision(CSV: CSV.ID, Scheduled: Scheduled.ID, Choice: choice)
    }
  }
  struct Decision: Encodable { let CSV, Scheduled, Choice: String }
  struct Intake: Encodable {
    let Version: String
    let Rows: [Candidate]
    var Decisions: [Decision] = []
    var StatementKey: String?
  }
  struct Scenario: Decodable {
    struct FundingSummary: Decodable {
      let Total, EstimatedIncomes: Int
      let FirstDeadline: String
      var deadline: String { FirstDeadline.isEmpty ? "なし" : FirstDeadline }
    }
    let Unknown: UnknownBreakdown?
    let Funding: FundingSummary?
    let WithoutIncome: BudgetChat.Impact.Coverage?
    let Undated: [String: Int]?
    struct ForecastView: Decodable {
      let Days: [Cash.Row]?
      let Periods: [BudgetChat.Period]?
    }
    let Forecast: ForecastView
    func firstIncrease(from before: Scenario) -> (date: String, extra: Int)? {
      guard let a = before.Forecast.Days, let b = Forecast.Days, a.first?.Date == b.first?.Date
      else { return nil }
      for (old, next) in zip(a, b) {
        guard old.Date == next.Date, let x = old.Cumulative, let y = next.Cumulative
        else { return nil }
        if y > x { return (next.Date, y - x) }
      }
      return nil
    }
    func closing(_ day: String) -> String {
      Forecast.Days?.first { $0.Date == day }.map { yen($0.Closing) } ?? "期間外"
    }
  }
  struct Review: Decodable {
    let Extension: FactInput.Extension?
    let ID, Version: String
    let Before, After: Scenario
    let BeforeBalance: Balance
    let AfterBalance: Balance?
    let Rows: [Row]?
    let Pairs, MatchedIncome, MatchedDebits: [Pair]?
    let Items, PastPending, PastConfirmed: [Item]?
    var dates: [String] {
      let changed = (Rows ?? []).flatMap { [$0.Before?.Date ?? "", $0.Candidate.Fact.Date] }
      let linked = (MatchedIncome ?? []).flatMap { [$0.Scheduled.Date, $0.CSV.Date] }
      return Set((changed + linked).filter { !$0.isEmpty }).sorted()
    }
  }
  struct Token: Encodable { let ID, Version, OperationID: String }
  struct Result: Decodable {
    let BudgetGaps: [Cash.BudgetGap]?
    let Count: Int
    let Version: String
    let Current: Scenario
  }
  struct Empty: Decodable {}
  struct RuleOption: Decodable {
    let Label, Text: String
  }
  struct SuggestedRule: Decodable {
    let Options: [RuleOption]?
    let Question, Category, First, Card, Last, ExistingID: String
    let Every, MonthsLater, PaymentDay: Int
    let Yen: Int
    let ByMonth: [String: Int]?
  }
  static func recurring(_ text: String, version: String, grant: BudgetChat.Grant?) async throws
    -> SuggestedRule
  {
    try await API.request(
      grant == nil ? "facts/recurring-input" : "facts/recurring-extract",
      body: JSONEncoder().encode(["Version": version, "Text": text]), simulatorKey: grant?.Key)
  }
  static func extract(_ text: String, grant: BudgetChat.Grant? = nil) async throws -> Batch {
    try await API.request(
      grant == nil ? "facts/lines" : "facts/extract", body: JSONEncoder().encode(["Text": text]),
      simulatorKey: grant?.Key)
  }
  static func review(_ version: String, _ drafts: [Draft], decisions: [Decision] = []) async throws
    -> Review
  {
    let rows = try drafts.filter { $0.value.Select }.map { try $0.checked() }
    guard !rows.isEmpty else { throw API.Issue("反映する行を選んでください。") }
    guard Set(rows.map { $0.Fact.ID }).count == rows.count else {
      throw API.Issue("同じ予定を複数回選んでいます。1件にまとめてください。")
    }
    return try await API.request(
      "facts/review",
      body: JSONEncoder().encode(Intake(Version: version, Rows: rows, Decisions: decisions)))
  }
  static let jst = TimeZone(secondsFromGMT: 9 * 3600)!
  static func format(_ date: Date) -> String {
    let f = ISO8601DateFormatter()
    f.timeZone = jst
    return f.string(from: date)
  }
  static func balanceCandidate(_ text: String, version: String, grant: BudgetChat.Grant? = nil)
    async throws -> Balance
  {
    struct Draft: Decodable {
      let Candidate: Balance?
      let Question: String
    }
    let draft: Draft = try await API.request(
      grant == nil ? "facts/balance-input" : "facts/balance-extract",
      body: JSONEncoder().encode(["Version": version, "Text": text]), simulatorKey: grant?.Key)
    guard let value = draft.Candidate else { throw API.Issue(draft.Question) }
    return value
  }
  static func rebase(
    _ basis: Basis, _ date: Date, _ amount: String, _ source: String, _ selection: [String: String],
    sixPeriods: Bool = true, decisions: [Decision] = []
  ) async throws -> Review {
    let stamp = format(date)
    let day = String(stamp.prefix(10))
    guard let n = Int(amount), !source.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
      day >= basis.Start, day <= basis.End
    else { throw API.Issue("計算期間内の日付と、円単位の残高、根拠を確認してください。") }
    var status = [String: String]()
    for item in basis.on(day) {
      guard let choice = selection[item.ID], choice == "included" || choice == "pending" else {
        throw API.Issue("当日の確定明細が残高に含まれるか選んでください。")
      }
      status[item.ID] = choice
    }
    let request = Rebase(
      SixPeriods: sixPeriods, Decisions: decisions,
      Version: basis.Version, Balance: Balance(AsOf: stamp, Source: source, Yen: n), Status: status)
    return try await API.request("facts/basis", body: JSONEncoder().encode(request))
  }
  static func discard(_ review: Review) async throws {
    try await discard(id: review.ID)
  }
  static func discard(id: String) async throws {
    if id.isEmpty { return }
    let _: Empty = try await API.request(
      "facts/discard", body: JSONEncoder().encode(["ID": id]))
  }
  static func confirm(_ token: Token) async throws -> Result {
    try await API.request("facts/confirm", body: JSONEncoder().encode(token))
  }
}
