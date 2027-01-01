import Foundation

struct BudgetChat {
  struct Connection: Decodable {
    let Enabled: Bool
    let Connected: Bool?
  }
  struct Recent: Decodable, Identifiable {
    let ThreadID, Version, Title, ExpiresAt: String
    let Revision: Int
    var id: String { ThreadID }
    var deadline: Date? {
      let parser = ISO8601DateFormatter()
      parser.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
      return parser.date(from: ExpiresAt) ?? ISO8601DateFormatter().date(from: ExpiresAt)
    }
    func resume(version: String) throws -> BudgetChat {
      guard !version.isEmpty, version == Version, Revision > 0, Revision < Int.max,
        ThreadID.wholeMatch(of: /[0-9a-f]{32}/) != nil,
        !Title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, Title.unicodeScalars.count <= 43,
        let deadline, deadline > Date()
      else { throw API.Issue("最新の家計で相談を選び直してください。", conflict: true) }
      return BudgetChat(id: ThreadID, revision: Revision)
    }
  }
  static func ownerReady() async throws -> Bool {
    let status: Connection = try await API.request("plan")
    return status.Enabled && status.Connected == true
  }
  static func recent(version: String) async throws -> [Recent] {
    let cards: [Recent] = try await API.request("consult/sessions")
    guard cards.count <= 20, Set(cards.map(\.id)).count == cards.count else {
      throw API.Issue("相談を取得できません。")
    }
    return try cards.filter { card in
      if let deadline = card.deadline, deadline <= Date() { return false }
      _ = try card.resume(version: version)
      return true
    }
  }
  func verifyOwner(version: String) async throws {
    if id.isEmpty {
      guard try await Self.ownerReady() else { throw API.Issue("ChatGPTとの接続を確認してください。") }
    } else {
      let cards = try await Self.recent(version: version)
      guard cards.contains(where: { $0.id == id && $0.Revision == revision }) else {
        throw API.Issue("相談が更新されたか、有効期限が切れました。選び直してください。", conflict: true)
      }
    }
  }
  struct Start: Decodable { let ThreadID: String }
  struct Message: Encodable {
    let ThreadID, Question, RequestID: String
    let ExpectedVersion: String?
    let Revision: Int
  }
  struct Selection: Encodable {
    let ThreadID, Version, OperationID: String
    let Revision, Number: Int
  }
  struct Difference: Decodable, Equatable {
    struct Creation: Decodable, Equatable {
      let Mode: String
      let Yen: Int
      var label: String {
        switch Mode {
        case "rate": return "1日" + yen(Yen)
        case "dated": return "一括"
        case "hold": return "初日に予算を確保（支払日未定）"
        default: return "総額を日割り"
        }
      }
    }
    struct HoldAmount: Decodable, Equatable {
      let Mode, Payment, PreviousMode, PreviousPayment: String?
      var previous: String {
        if PreviousMode == "daily" { return "日割り" }
        if let date = PreviousPayment { return date + " に一括" }
        return "確保済み"
      }
      var allocation: String? {
        switch Mode {
        case "hold": return "残額を確保"
        case "daily": return "日割り"
        case "dated": return (Payment ?? "") + " に一括"
        case "unknown": return "未配分（計算外）"
        default: return nil
        }
      }
      let Date: String
      let Remaining: Int
    }
    let Hold: HoldAmount?
    let New: Creation?
    let ID, Category, Start, End: String
    let Before, After, Delta: Int
  }
  struct Period: Decodable {
    let Start, End, FirstGap, WorstDate: String
    let MaxGap, Additional: Int
    func overlaps(_ d: Difference) -> Bool {
      if let day = d.Hold?.PreviousPayment, Start <= day && day <= End { return true }
      if let day = d.Hold?.Payment, Start <= day && day <= End { return true }
      return Start <= d.End && d.Start <= End
    }
  }
  struct Timeline: Decodable {
    let Periods: [Period]
    let Days: [Cash.Row]
    func closing(_ end: String) -> String {
      Days.first { $0.Date == end }.map { yen($0.Closing) } ?? "未確認"
    }
  }
  struct Scenario: Decodable {
    let Forecast: Timeline
    let Undated: [String: Int]?
  }
  struct Impact: Decodable {
    let FirstIncrease, FirstIncreaseWithoutIncome: FundingIncrease?
    let Unknown: UnknownBreakdown?
    struct Coverage: Decodable {
      let FirstDeadline: String
      let Total: Int
      var deadline: String { FirstDeadline.isEmpty ? "なし" : FirstDeadline }
    }
    struct Payment: Decodable {
      let ID, Date: String
      let Outside: Bool
    }
    let Through: String
    let EstimatedIncomes: Int
    struct CoveragePair: Decodable {
      let Current, Proposed: Coverage
    }
    let WithoutIncome: CoveragePair?
    let Current, Proposed: Coverage
    let Payments: [Payment]?
  }
  struct DailyConversion: Decodable {
    struct Adjustment: Decodable {
      let Category, Payment: String
      let Reduction, BeforePayment: Int
      let DailyOnly: Impact.Coverage
    }
    let Offset: Adjustment?
    let Start, End: String
    let Days, Yen, Spent, Limit: Int
    var formula: String {
      "利用済み" + yen(Spent) + " ＋ " + yen(Yen) + " × " + String(Days) + "日 ＝ " + yen(Limit)
    }
  }
  struct Comparison: Decodable {
    let Daily: DailyConversion?
    let Impact: BudgetChat.Impact
    let Version: String
    let Current, Proposed: Scenario
    let Differences: [Difference]
    var affected: [Period] {
      Current.Forecast.Periods.filter { p in Differences.contains { p.overlaps($0) } }
    }
  }
  struct Proposal: Decodable { let Result: Comparison }
  struct Advice: Decodable {
    struct Other: Decodable {
      let PolicyScope: String?
      let Date, SalaryDate, Confidence, Policy: String
      let PaymentBalance, Remaining: Int
    }
    let PolicyScope: String?
    let Category, Use, Payment, Policy, FirstGap: String
    let DailyBeforeUse: Int?
    let Amount, Remaining, After, BeforePaymentBalance, PaymentBalance, DebitFirstGap, Gap,
      PriorGap: Int
    let Later: Other?
  }
  struct FactQuery: Codable { let Kind, Start, End, Category: String }
  struct Source: Decodable {
    let FactQuery: BudgetChat.FactQuery?
    let Title, Scope, Detail: String
  }
  struct DailyRate: Decodable {
    let Start, End: String
    let Days, Yen: Int
    var label: String { (Start == End ? Start : Start + " 〜 " + End) + "（" + String(Days) + "日間）" }
  }
  struct AlternateRoom: Decodable {
    let WithinDaily: [DailyRate]?
    let Feasible: Bool
    let Maximum, WithinBudget, MinimumTotal, CurrentTotal: Int
    let Boundary: String
    let DebitRisk: Cash.Due?
    let Deadlines: [Cash.Due]?
  }
  struct Room: Decodable {
    struct Conditions: Decodable {
      let TrialNet, HeldTrial: Int?
      let AvailableFrom: String
      let BeforeAvailable: Int
      let ExcludeEstimatedIncome: Bool
      let Moves: [FundingPreview.Move]?
      let MoveCategories: [String: String]?
    }
    let Simulation: Conditions?
    let Delays: [FundingPreview.Change]?
    let Draft: Bool?
    let BudgetDaily, WithinDaily: [DailyRate]?
    let WithoutIncome: AlternateRoom?
    var previewChoices: [String] {
      guard Draft != true, Feasible else { return [] }
      var choices = [String]()
      let alt = WithoutIncome
      let distinct = alt?.Feasible == true && alt?.Maximum != Maximum
      if Spent + Maximum != Limit { choices.append(alt != nil ? "見込み入金を含む上限で試算して" : "この上限で試算して") }
      if let alt, distinct, Spent + alt.Maximum != Limit { choices.append("見込み入金を除いた上限で試算して") }
      return choices
    }
    let Category, Start, End, Through, Mode, Payment, Boundary, CurrentDeadline: String
    let Limit, Spent, Remaining, Maximum, WithinBudget, CurrentTotal, MinimumTotal: Int
    let Feasible: Bool
    let Deadlines: [Cash.Due]?
    let DebitRisk: Cash.Due?
    let Unknown: UnknownBreakdown
    let EstimatedIncomes, UnknownFacts, UndatedBudgets: Int
  }
  struct BudgetPair: Decodable {
    struct Span: Decodable {
      let Start, End: String
      let Pause: Bool
      let Text: String?
      var label: String {
        (Start == End ? Start : Start + "〜" + End) + "　" + (Pause ? "方針を休止" : Text ?? "未設定")
      }
    }
    struct Period: Decodable {
      let Start, End: String
      let Limit, Spent, Remaining: Int
      let Policies: [Span]
    }
    struct Totals: Decodable { let Limit, Spent, Remaining: Int }
    let Category, Missing: String
    let Current, Next: Period?
    let Delta: Totals?
  }
  struct PaymentMix: Decodable {
    struct TransfersSummary: Decodable {
      let Charge, ATM, Count, Excluded, Estimated: Int
      let ChargeAssigned, ATMAssigned, ChargeUnmatched, ATMUnmatched: Int?
      let Later: Int?
    }
    struct BudgetSummary: Decodable { let Limit, Spent, Remaining: Int }
    let Debit, Charge, ATM, Prior: Int
    let Transfers: TransfersSummary?
    let Budget: BudgetSummary?
  }

  struct Spending: Decodable {
    let Mix: PaymentMix?
    let Start, End, Category: String
    let Purchases, Count, Used, Later, Due, Earlier, EstimatedDue, DueCount: Int
  }
  struct BudgetCheck: Decodable {
    let Scope: String
    let Gaps: [Cash.BudgetGap]?
    var label: String {
      Scope + "の未設定区間（" + String(Gaps?.count ?? 0) + "件）"
    }
  }
  struct ServiceEnd: Decodable, Identifiable {
    let Version, Category, Last, RuleID, Question: String
    var id: String { Category }
  }
  struct TrialDraft: Decodable, Identifiable {
    let Version: String
    let Row: FactInput.Row
    var id: String { Row.Candidate.Fact.ID }
  }
  struct FactWindow: Decodable {
    let Start, End: String
    let ConfirmedIncome, EstimatedIncome, ConfirmedExpense, EstimatedExpense: Int
    let Warning: String?
    let Periods: [FactWindow]?
    let Missing: String?
    var periodTitle: String {
      let rows = Periods ?? []
      let gaps = rows.filter { $0.Missing != nil }.count
      return "期間別の内訳（" + String(rows.count) + "期間）"
        + (gaps == 0 ? "" : "　うち" + String(gaps) + "期間で入金か出金が0件")
    }
    var title: String { "試算前の入出金　" + Start + " 〜 " + End }
    var income: String { "入金　確定 " + String(ConfirmedIncome) + "件 ・ 見込み " + String(EstimatedIncome) + "件" }
    var expense: String { "出金　確定 " + String(ConfirmedExpense) + "件 ・ 見込み " + String(EstimatedExpense) + "件" }
  }
  struct Reply: Decodable {
    struct ExpensePlan: Decodable {
      let Amount: Int
      let Draft: BudgetChat.TrialDraft?
      let Plan: Cash.Plan
      var title: String { Amount == 0 ? "現行" : yen(Amount) + "の支出" }
    }
    let ExpenseHeld: Bool?
    let ExpensePlans: [ExpensePlan]?
    var canRecheckExpense: Bool { (ExpensePlans?.count ?? 0) > 1 }
    let ReaskQuestion: String?
    let FactWindows: [FactWindow]?
    let DelayIncome: BudgetChat.TrialDraft?
    let TrialIncome: BudgetChat.TrialDraft?
    let ServiceEnds: [ServiceEnd]?
    let Rechecked: Bool?
    let Reallocated: Bool?
    let BudgetChecks: [BudgetCheck]?
    let Spending: [Spending]?
    let DraftChoices: [String]?
    let SpendingChoices: [String]?
    let BudgetPairs: [BudgetPair]?
    struct ChatDisclosure: Decodable {
      let Route: String
      let Calls, Previous, Results: Int
    }
    let Disclosure: ChatDisclosure?
    var disclosureText: String {
      guard let info = Disclosure else { return "この回答の外部AIへの送信状況は確認できません。" }
      switch info.Route {
      case "local": return "今回はアプリ内で処理しました。外部AIへの送信はありません。"
      case "demo": return "ローカルの模擬応答です。外部AIへの送信はありません。"
      case "chatgpt":
        return "ChatGPTに質問を送信しました。通信は\(info.Calls)回、送信した会話履歴は\(info.Previous)往復分、照会・試算結果は\(info.Results)件です。"
      default: return "この回答の外部AIへの送信状況は確認できません。"
      }
    }
    let LocalPreview: Bool?
    let PairPrompt: String?
    let CardPrompt: String?
    var followUpChoices: [String] {
      if let choices = DraftChoices ?? SpendingChoices { return choices }
      if CardPrompt == "date" { return ["カードの引落日", "副業の最短入金日", "変更しない"] }
      if CardPrompt == "yen" { return ["カード払いの金額", "手数料", "変更しない"] }
      return PairPrompt == "month" ? ["今月だけ変更して", "翌月だけ変更して"] : []
    }
    let Rooms: [Room]?
    let Sources: [Source]?
    let PreviousCount: Int?
    let Text, Version: String
    let Revision: Int
    let Proposals: [Proposal]?
    let Funding: [FundingPreview]?
    let Advice: [Advice]?
  }
  struct Saved: Decodable {
    let Unknown: UnknownBreakdown?
    let WithoutIncome: Impact.Coverage?
    let BudgetGaps: [Cash.BudgetGap]?
    let Coverage: Impact.Coverage
    let EstimatedIncomes: Int?
    let Payments: [Impact.Payment]?
    let Version: String
    let Differences: [Difference]
    let Current: Scenario
  }
  private(set) var id = ""
  private(set) var revision = 0
  private(set) var last: Reply?
  struct Grant: Decodable { let Key: String }
  static func connect(_ code: String, forFacts: Bool = false) async throws -> Grant {
    #if targetEnvironment(simulator) || KAVALAN_SWIFT_CHECK
      guard code.utf8.count == 8, code.utf8.allSatisfy({ (48...57).contains($0) }) else {
        throw API.Issue("8桁の接続コードを入力してください。")
      }
      let grant: Grant = try await API.request(
        forFacts ? "plan/simulator/connect-facts" : "plan/simulator/connect",
        body: JSONEncoder().encode(["Code": code]))
      guard grant.Key.utf8.count == 43 else { throw API.Issue("接続を確認できません。") }
      return grant
    #else
      throw API.Issue("接続には同じMacのシミュレータを使用してください。")
    #endif
  }
  static func usesPlan() async throws -> Bool {
    let status: Connection = try await API.request("plan")
    return status.Enabled
  }
  struct Lookup: Encodable {
    let ThreadID, RequestID, Version: String
    let Revision: Int
  }
  func prepare(_ question: String, grant: Grant? = nil) async throws -> BudgetChat {
    guard !question.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
      question.utf8.count <= 16384
    else { throw API.Issue("質問が空か長すぎます。") }
    var next = self
    if id.isEmpty {
      if API.ownerSession {
        guard grant == nil, try await Self.ownerReady() else {
          throw API.Issue("ChatGPTとの接続を確認してください。")
        }
      } else if try await Self.usesPlan() != (grant != nil) {
        throw API.Issue("接続方法が変わりました。相談を開き直してください。")
      }
      let start: Start = try await API.request("threads", body: Data("{}".utf8))
      next.id = start.ThreadID
    }
    return next
  }
  func ask(_ question: String, grant: Grant? = nil, requestID: String = UUID().uuidString, expectedVersion: String? = nil) async throws -> BudgetChat {
    let next = try await prepare(question, grant: grant)
    let input = Message(ThreadID: next.id, Question: question, RequestID: requestID, ExpectedVersion: expectedVersion ?? last?.Version, Revision: revision)
    #if DEBUG && targetEnvironment(simulator) && DEVICE_TRIAL
      guard API.origin == "https://127.0.0.1:19443", let expectedVersion else {
        throw API.Issue("隔離した試験環境でのみ実行できます。")
      }
      async let response: Void = DeviceTrial.respond(requestID: requestID, version: expectedVersion, question: question)
    #endif
    let answer: Reply = try await API.request(
      "consult/chat", body: JSONEncoder().encode(input), simulatorKey: grant?.Key)
    #if DEBUG && targetEnvironment(simulator) && DEVICE_TRIAL
      try await response
    #endif
    return try next.received(answer)
  }
  func retrieve(_ lookup: Lookup, grant: Grant?) async throws -> BudgetChat {
    guard lookup.ThreadID == id, lookup.Revision == revision + 1 else {
      throw API.Issue("相談が変わりました。")
    }
    let answer: Reply = try await API.request(
      "consult/reply", body: JSONEncoder().encode(lookup), simulatorKey: grant?.Key)
    guard answer.Version == lookup.Version else { throw API.Issue("家計が更新されました。") }
    return try received(answer)
  }
  private func received(_ answer: Reply) throws -> BudgetChat {
    var next = self
    guard !next.id.isEmpty, answer.Revision == revision + 1, !answer.Version.isEmpty,
      last == nil || last?.Version == answer.Version
    else { throw API.Issue("最新の予算から相談し直してください。") }
    next.revision = answer.Revision
    next.last = answer
    return next
  }
  func choose(_ index: Int) -> Selection? {
    guard let last, let options = last.Proposals, options.indices.contains(index),
      options[index].Result.Version == last.Version, !options[index].Result.Differences.isEmpty
    else { return nil }
    return Selection(
      ThreadID: id, Version: last.Version, OperationID: UUID().uuidString, Revision: revision,
      Number: index + 1)
  }
  private struct Recheck: Decodable {
    let ThreadID: String
    let Reply: BudgetChat.Reply
  }
  func recheckExpense(_ index: Int) async throws -> BudgetChat {
    guard let last, let rows = last.ExpensePlans, index > 0, rows.indices.contains(index),
      rows[index].Amount > 0, !id.isEmpty else { throw API.Issue("支出案を選んでください。") }
    let selection = Selection(ThreadID: id, Version: last.Version, OperationID: UUID().uuidString,
      Revision: revision, Number: index)
    let result: Recheck = try await API.request("recheck/expense", body: JSONEncoder().encode(selection))
    let answer = result.Reply
    guard answer.Rechecked == true, !answer.Version.isEmpty, answer.Version != last.Version,
      (answer.Proposals ?? []).isEmpty,
      answer.ExpenseHeld != true || (!result.ThreadID.isEmpty && answer.DraftChoices?.count == 2),
      (answer.ExpensePlans ?? []).map(\.Amount) == (result.ThreadID.isEmpty || answer.ExpenseHeld == true ? [] : [0, rows[index].Amount]),
      result.ThreadID.isEmpty || answer.Revision == 1
    else { throw API.Issue("最新の家計と照合できませんでした。") }
    return BudgetChat(id: result.ThreadID, revision: answer.Revision, last: answer)
  }
  static func recheck(_ selection: Selection) async throws -> BudgetChat {
    let result: Recheck = try await API.request("recheck", body: JSONEncoder().encode(selection))
    let answer = result.Reply
    guard answer.Rechecked == true, answer.Version != selection.Version,
      result.ThreadID.isEmpty ? (answer.Proposals ?? []).isEmpty : answer.Revision == 1
    else { throw API.Issue("最新の家計と照合できませんでした。") }
    return BudgetChat(id: result.ThreadID, revision: answer.Revision, last: answer)
  }
  static func apply(_ selection: Selection) async throws -> Saved {
    try await API.request("confirm", body: JSONEncoder().encode(selection))
  }
}

#if DEBUG && targetEnvironment(simulator) && DEVICE_TRIAL
enum DeviceTrial {
  struct DeviceTask: Decodable {
    struct TurnData: Decodable {
      struct Exchange: Decodable { let Result: String }
      let Version, Question: String
      let Previous: [String]?
      let History: [Exchange]?
    }
    let ID, Instruction: String
    let Turn: TurnData
  }

  static func exchange(_ path: String, _ body: [String: String]) async throws -> Data? {
    var request = URLRequest(url: URL(string: API.origin + "/v1/plan/" + path)!)
    request.httpMethod = "POST"
    request.setValue(API.origin, forHTTPHeaderField: "Origin")
    request.setValue("application/json", forHTTPHeaderField: "Content-Type")
    request.setValue("chatgpt", forHTTPHeaderField: "X-Kavalan-Plan")
    request.httpBody = try JSONEncoder().encode(body)
    let (data, response) = try await API.data(for: request)
    switch (response as? HTTPURLResponse)?.statusCode {
    case 204: return nil
    case 200 where path == "turn": return data
    default: throw API.Issue("模擬端末との通信に失敗しました。")
    }
  }

  static func respond(requestID: String, version: String, question: String) async throws {
    let independent = question == "食費を350円にする案"
    var previousID = ""
    for step in 0...1 {
      var input: Data?
      for _ in 0..<60 {
        input = try await exchange("turn", ["RequestID": requestID])
        if input != nil { break }
        try await Task.sleep(for: .milliseconds(100))
      }
      guard let input else { throw API.Issue("相談が届きませんでした。") }
      let task = try JSONDecoder().decode(DeviceTask.self, from: input)
      guard !task.ID.isEmpty, task.ID != previousID, !task.Instruction.isEmpty,
        task.Turn.Version == version, task.Turn.Question == question,
        (task.Turn.Previous ?? []).isEmpty == independent, (task.Turn.History ?? []).count == step
      else { throw API.Issue("相談の引き継ぎを確認できません。") }
      previousID = task.ID
      let output: String
      if step == 0 {
        let limit = independent ? 350 : 400
        output = #"{"Preview":{"Version":"trial","Changes":[{"ID":"food","Limit":\#(limit)}]}}"#
      } else {
        guard task.Turn.History?.first?.Result.contains("Differences") == true else { throw API.Issue("試算結果がありません。") }
        output = #"{"Answer":"食費の試算を確認しました"}"#
      }
      _ = try await exchange("reply", ["RequestID": requestID, "ID": task.ID, "Output": output])
    }
  }
}
#endif
