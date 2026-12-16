import Foundation

func yen(_ n: Int) -> String { n.formatted(.number.locale(Locale(identifier: "ja_JP"))) + "円" }

struct BillRevision: Decodable {
  let First, Confirmed, AllocationChanged: Bool
  let Payment: String
  let Amount: Int
  func summary(_ current: Int) -> String {
    if First { return "初回登録" }
    let delta = current - Amount
    let previous = Payment + "　" + yen(Amount) + (Confirmed ? "（確定）" : "（見込み）")
    return "前回 " + previous + "\n前回比 " + (delta > 0 ? "+" : "") + yen(delta)
      + (AllocationChanged ? " ・ 継続利用の内訳を変更" : "")
  }
}

struct Cash: Decodable {
  struct BudgetGap: Decodable, Hashable {
    let Category, Start, End: String
  }
  struct PendingSummary: Decodable {
    let MissingDate, MissingAmount, MissingBoth, Awaiting: Int
    var text: String {
      var items = [String]()
      if MissingAmount > 0 { items.append("金額未確認 " + String(MissingAmount) + "件") }
      if MissingDate > 0 { items.append("日付未定 " + String(MissingDate) + "件") }
      if MissingBoth > 0 { items.append("日付・金額とも未定 " + String(MissingBoth) + "件") }
      if Awaiting > 0 { items.append("確認待ち " + String(Awaiting) + "件") }
      return items.joined(separator: " ・ ")
    }
  }
  let Pending: PendingSummary?
  struct Guidance: Decodable {
    let BalanceOnly, CheckFacts, CheckBudgets: Bool
    let Title, Detail: String
  }
  let InputNotice: Guidance?
  let BudgetGaps: [BudgetGap]?
  struct Income: Decodable {
    let ID, Category, Date: String
    let Yen: Int
  }
  let EstimatedIncome: [Income]?
  struct BalanceLine: Decodable {
    let AsOf, Source: String
    let Yen: Int
  }
  struct Entry: Decodable {
    let Category, Date, Confidence, Source, Reason: String
    let Budget: Bool
    let Mode: String?
    struct InvoiceDetail: Decodable {
      struct Item: Decodable {
        let Label, Use, Payment, Reason: String
        let Included, OtherBills, Remaining: Int
      }
      let Card, Payment: String
      let Total, Unassigned: Int
      let Previous: BillRevision?
      let Confirmed: Bool?
      let PostponementFee: Int?
      let Items: [Item]
    }
    let Invoice: InvoiceDetail?
    let PendingID, PendingKind: String?
    var pendingReason: String {
      if let PendingKind { return PendingKind }
      if Reason == "確認待ち" { return "awaiting" }
      return Reason == "金額未確認" ? "amount" : ""
    }
    let CorrectionKey: String?
    let Yen: Int?
    var status: String {
      if !Reason.isEmpty { return Reason }
      if Budget && Mode == "hold" { return "予算を確保 ・ 支払日未定" }
      if Budget { return Mode == "daily" ? "予算 ・ 日割り" : Mode == "dated" ? "予算 ・ 一括" : "予算" }
      return Confidence == "confirmed" ? "確定" : "見込み"
    }
  }
  struct Budget: Decodable {
    let ID, Category, Start, End, Mode, Payment: String
    let Limit, Spent: Int
    var remaining: Int { max(0, Limit - Spent) }
    func last(_ start: String) -> String { Mode == "dated" ? max(Payment, start) : End }
  }
  struct Month: Decodable {
    let Date: String
    let Required, Planned: Int
    let Payday, Confidence: String?
    let RequiredRisk, PlannedRisk: Int?
  }
  struct Row: Decodable {
    let Date: String
    let Closing, DebitFirstGap, Additional: Int
    let Cumulative: Int?
    var warning: String? {
      var lines = [String]()
      if Closing < 0 { lines.append("日末に" + yen(-Closing) + "不足") }
      if DebitFirstGap > 0 { lines.append("出金が先なら" + yen(DebitFirstGap) + "不足") }
      return lines.isEmpty ? nil : lines.joined(separator: " ・ ")
    }
  }
  struct Report: Decodable {
    let Days: [Row]
  }
  struct Alerts: Decodable {
    let FirstClosing, FirstDebit: Row?
    var text: String {
      var lines = [String]()
      if let gap = FirstClosing { lines.append(gap.Date + " までに手取り" + yen(-gap.Closing) + "が必要") }
      if let debit = FirstDebit {
        lines.append(debit.Date + " 出金が先なら" + yen(debit.DebitFirstGap) + "不足（補填前）")
      }
      return lines.isEmpty ? "反映分では不足なし" : lines.joined(separator: "\n")
    }
    var firstDate: String? { [FirstClosing?.Date, FirstDebit?.Date].compactMap { $0 }.min() }
  }
  struct Period: Decodable {
    let Start, End, FirstGap, WorstDate: String
    let MaxGap, Additional, Closing, Cumulative: Int
    var label: String {
      Start + " 〜 " + (Start.prefix(4) == End.prefix(4) ? String(End.suffix(5)) : End)
    }
    func contains(_ date: String) -> Bool { Start <= date && date <= End }
  }
  struct Due: Decodable {
    let Date: String
    let Additional, Cumulative: Int
  }
  struct Plan: Decodable {
    let Periods: [Period]
    let Deadlines, DebitRisks: [Due]?
    let Total, BeforeAvailable: Int
  }
  let Version: String
  let Balance: BalanceLine
  struct IncomeDifference: Decodable {
    let Date: String
    let Current, Without: Int
    var difference: String { yen(Without - Current) }
  }
  struct IncomeImpact: Decodable {
    let FirstExtra, FirstDebit: IncomeDifference?
    let CurrentFirst, First: String
    let CurrentTotal, Total: Int
    let Periods: [Period]
    let Deadlines: [Due]?
    var notice: String? {
      if let d = FirstExtra { return "見込み入金を除くと " + d.Date + " までにさらに" + d.difference + "必要" }
      if let d = FirstDebit { return "見込み入金を除くと " + d.Date + " の出金先行時にさらに" + d.difference + "不足" }
      return nil
    }
  }
  struct IncomeComparison: Decodable {
    let Count: Int
    let Required, Planned: IncomeImpact
  }
  struct CardRiskInfo: Decodable {
    struct Charge: Decodable {
      let Card, Category, Use, Payment: String
      var scope: CardMonth { CardMonth(Card: Card, Month: String(Payment.prefix(7))) }
      let Amount: Int
    }
    let Required, Planned: IncomeImpact
    let Amount: Int
    let Charges: [Charge]
    var scopes: [CardMonth] {
      var seen = Set<CardMonth>()
      return Charges.map { $0.scope }.filter { seen.insert($0).inserted }
    }
    var notice: String? {
      if let d = Planned.FirstExtra {
        return "未確認分を別払いにすると " + d.Date + " までにさらに" + d.difference + "必要"
      }
      if let d = Planned.FirstDebit {
        return "未確認分を別払いにすると " + d.Date + " の出金先行時にさらに" + d.difference + "不足"
      }
      return nil
    }
  }
  struct ExpenseComparison: Decodable {
    struct Expense: Decodable {
      let Date, Category: String
      let Card: String?
      let Amount: Int
    }
    let Items: [Expense]
    let Amount: Int
    let Required, Planned: IncomeImpact
  }
  let AwaitingExpenses: ExpenseComparison?
  let AwaitingUnavailable: Bool?
  let CardRisk: CardRiskInfo?
  let WithoutIncome: IncomeComparison?
  let RequiredAlerts, PlannedAlerts: Alerts
  let Required, Planned: Report
  let RequiredFunding, PlannedFunding: Plan
  struct ImpactRow: Decodable {
    let RequiredOpening, PlannedOpening, Income, Expense, Allocation, BeforeAllocation,
      RequiredPrior, PlannedPrior: Int
  }
  let Impact: [String: ImpactRow]
  struct PeriodSource: Decodable {
    let Kind, Category, Total: String
    let Lines: [Line]
    var title: String {
      (Kind == "budget" ? "予算" : Kind == "income" ? "入金" : "出金") + " ・ " + Category
    }
    struct Line: Decodable {
      let Date, Yen, Confidence, Mode: String
      var label: String {
        switch Mode {
        case "daily": return "日割り"
        case "dated": return "一括"
        case "hold": return "確保分"
        default: return Confidence == "confirmed" ? "確定" : "見込み"
        }
      }
    }
  }
  struct PeriodBalance: Decodable {
    let Sources: [PeriodSource]?
    func sources(_ planned: Bool) -> [PeriodSource] {
      (Sources ?? []).filter { planned || $0.Kind != "budget" }
    }
    let End, RequiredOpening, PlannedOpening, Income, EstimatedIncome: String
    let Expense, EstimatedExpense, Allocation, RequiredClosing, PlannedClosing: String
    static func amount(_ value: String) -> String {
      guard let n = Decimal(string: value, locale: Locale(identifier: "en_US_POSIX")) else { return "確認できません" }
      return n.formatted(.number.locale(Locale(identifier: "ja_JP"))) + "円"
    }
  }
  let PeriodBalances: [String: PeriodBalance]?
  let Entries: [Entry]
  let Budgets: [Budget]?
  let MonthEnds, PeriodEnds, BeforePaydays: [Month]?
  var start: String { Planned.Days.first?.Date ?? "" }
  var end: String { Planned.Days.last?.Date ?? "" }
  var eligible: [Budget] {
    (Budgets ?? []).filter {
      $0.Mode != "unknown" && $0.remaining > 0 && $0.End >= start && $0.Start <= end
        && $0.last(start) >= start && $0.last(start) < end
    }
  }
  func excluded(_ planned: Bool) -> [Entry] {
    Entries.filter { !$0.Reason.isEmpty && (planned || !$0.Budget) }
  }
  func included(_ date: String, _ planned: Bool) -> [Entry] {
    Entries.filter { $0.Date == date && $0.Reason.isEmpty && (planned || !$0.Budget) }
  }
  struct PeriodReview {
    let period: Period
    let days: [Row]
    let missing, awaiting: [Entry]
    var debitCount: Int { days.filter { $0.DebitFirstGap > 0 }.count }
    var summary: String {
      var lines = [String]()
      if !period.FirstGap.isEmpty { lines.append("最初の不足 " + period.FirstGap) }
      if debitCount > 0 { lines.append("出金順に注意 " + String(debitCount) + "日") }
      if !missing.isEmpty { lines.append("金額未確認 " + String(missing.count) + "件") }
      if !awaiting.isEmpty { lines.append("確認待ち " + String(awaiting.count) + "件") }
      return lines.isEmpty ? "反映分では不足なし" : lines.joined(separator: " ・ ")
    }
    func awaitingNames(_ day: Row) -> [String] {
      awaiting.filter { $0.Date == day.Date }.map(\.Category)
    }
    func unknown(_ day: Row) -> [String] {
      missing.filter { $0.Date == day.Date }.map(\.Category)
    }
  }

  func periodReviews(_ planned: Bool) -> [PeriodReview] {
    let days = planned ? Planned.Days : Required.Days
    let periods = planned ? PlannedFunding.Periods : RequiredFunding.Periods
    let pending = excluded(planned).filter {
      !$0.Date.isEmpty && ($0.pendingReason == "amount" || $0.pendingReason == "awaiting")
    }
    let dates = Set(pending.map(\.Date))
    return periods.map { period in
      PeriodReview(
        period: period,
        days: days.filter { day in
          period.contains(day.Date)
            && (day.Closing < 0 || day.DebitFirstGap > 0 || dates.contains(day.Date))
        },
        missing: pending.filter { period.contains($0.Date) && $0.pendingReason == "amount" },
        awaiting: pending.filter { period.contains($0.Date) && $0.pendingReason == "awaiting" })
    }
  }
  var alert: String {
    let showResult = PlannedAlerts.firstDate != nil || InputNotice == nil
    return [InputNotice?.Title, showResult ? PlannedAlerts.text : nil,
            WithoutIncome?.Planned.notice, CardRisk?.notice].compactMap { $0 }.joined(
      separator: "\n")
  }
  static func load() async throws -> Cash {
    let v: Cash = try await API.request("cashflow")
    guard !v.start.isEmpty, !v.RequiredFunding.Periods.isEmpty, !v.PlannedFunding.Periods.isEmpty
    else { throw API.Issue("計算期間を確認してください。") }
    return v
  }
}
struct TransferDraft: Identifiable {
  let id = UUID()
  var budgetID: String
  var amount = "", fee = "0"
  var payment: Date
  static func date(_ text: String) -> Date? {
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX")
    f.dateFormat = "yyyy-MM-dd"
    return f.date(from: text)
  }
}
struct IncomeDraft: Identifiable {
  let income: Cash.Income
  var id: String { income.ID }
  var exclude = false
  var date: Date
}
struct CardMonth: Codable, Hashable {
  let Card, Month: String
  var label: String { Card + " ・ " + Month + "引落" }
}

struct UnknownBreakdown: Decodable {
  var count: Int { Income + Debit + MissingAmount + Zero }
  var detail: String { summary + "（うち日付未定 " + String(Undated) + "件）" }
  let Income, Debit, MissingAmount, Zero, Undated: Int
  var summary: String {
    var parts = ["入金 " + String(Income) + "件", "出金 " + String(Debit) + "件", "金額不明 " + String(MissingAmount) + "件"]
    if Zero > 0 { parts.append("0円 " + String(Zero) + "件") }
    return parts.joined(separator: " ・ ")
  }
}

struct FundingIncrease: Decodable {
  let Date: String
  let Current, Proposed, Extra: Int
  func summary(_ label: String) -> String {
    Date + " までに" + label + "より " + yen(Extra) + " 多く必要です。"
  }
}

struct FundingPreview: Decodable {
  let Through, AvailableUntil: String?
  let DelayIncome: BudgetChat.TrialIncome?
  let TrialIncome: BudgetChat.TrialIncome?
  struct Relief: Decodable {
    let Start, Ends, PeakDate: String
    let Initial, Peak: Int
    var summary: String { summary(relativeTo: "振替前") }
    func summary(relativeTo label: String) -> String {
      var line = Start + " 時点で必要な手取りの累計が " + yen(Initial) + " 減ります。"
      if Peak > Initial { line += "差が最大になるのは " + PeakDate + " で、" + yen(Peak) + " です。" }
      line += Ends.isEmpty ? "予測期間の末日まで" + label + "を下回ります。" : Ends + " に" + label + "と同額以上になります。"
      return line
    }
  }
  let CardRelief: [Relief]?
  var reliefSummary: String? {
    guard !(Moves ?? []).isEmpty else { return nil }
    let lines = (CardRelief ?? []).map { $0.summary }
    let body = lines.isEmpty ? "必要な手取りの累計が減る日はありません。" : lines.joined(separator: "\n")
    return "カード払いの効果（ほかの条件は同じ）\n" + body
  }
  let FirstIncrease: FundingIncrease?
  let UnknownFacts, CurrentUndated, ProposedUndated: Int
  let Unknown: UnknownBreakdown
  let BudgetPreview: Bool?
  struct Delay: Codable {
    let FactID, Date: String
    let Exclude: Bool
  }
  struct Change: Decodable {
    let Original, Category, Date: String
    let FactID: String
    let Exclude: Bool
    var description: String {
      Category + " " + Original + " → " + (Exclude ? "期間内の入金なし" : Date)
    }
  }
  let ExcludeEstimatedIncome: Bool
  let HeldTrial: Int?
  let DistinctTrial: Bool?
  let TrialNet: Int?
  var trialSummary: String? {
    guard let net = TrialNet else { return nil }
    return AvailableFrom + " に副業手取り " + yen(net)
      + (DistinctTrial == true ? "を別の収入として試算（未登録）" : "を仮定（未登録）")
  }
  var remainingSummary: String {
    "入金日前 " + yen(Proposed.BeforeAvailable) + " ・ 当日以降に追加 "
      + yen(Proposed.Total - Proposed.BeforeAvailable)
  }
  let PendingScope: CardMonth?
  let IncludeAwaitingExpenses: Bool?
  let SeparatePendingCards: Bool?
  let PendingCount, PendingAmount: Int?
  var pendingSummary: String? {
    if IncludeAwaitingExpenses == true, let count = PendingCount, let amount = PendingAmount {
      return count == 0 ? "試算に加えられる確認待ちの支出はありません。"
        : "確認待ちの支出 " + String(count) + "件 ・ " + yen(amount) + "を仮に計上"
    }
    return cardSummary
  }
  var cardSummary: String? {
    guard SeparatePendingCards == true, let count = PendingCount, let amount = PendingAmount else {
      return nil
    }
    let prefix = PendingScope.map { $0.label + "のみ ・ " } ?? ""
    return prefix
      + (count == 0
        ? "別払いの試算対象はありません。" : "未確認分 " + String(count) + "件 ・ " + yen(amount) + "を各引落予定日に別払いと仮定")
  }
  let ExcludedCount: Int
  var exclusionSummary: String {
    ExcludedCount == 0
      ? "除外する見込み入金はありません。" : "見込み入金を全件除外（" + String(ExcludedCount) + "件）。確定入金と生活費の予算を含めます。"
  }
  var comparisonSummary: String {
    "必要な手取り　" + yen(Current.Total) + " → " + yen(Proposed.Total)
  }
  let Delays: [Change]?
  struct Move: Codable {
    let BudgetID, Payment: String
    let Amount, Fee: Int
  }
  struct Input: Encodable {
    let Version, AvailableFrom: String
    let ExcludeEstimatedIncome: Bool
    let Delays: [Delay]
    let Moves: [Move]
    var IncludeAwaitingExpenses = false
    var SeparatePendingCards = false
    var PendingScope: CardMonth? = nil
    var TrialNet: Int? = nil
    var DistinctTrial = false
  }
  let Version, AvailableFrom: String
  let Current, Proposed: Cash.Plan
  let MoveCategories: [String: String]?
  let Moves: [Move]?
  func confirmDistinct() async throws -> FundingPreview {
    guard let net = HeldTrial else { throw API.Issue("確認待ちの入金がありません。") }
    let input = Input(
      Version: Version, AvailableFrom: AvailableFrom,
      ExcludeEstimatedIncome: ExcludeEstimatedIncome,
      Delays: (Delays ?? []).map { Delay(FactID: $0.FactID, Date: $0.Date, Exclude: $0.Exclude) },
      Moves: Moves ?? [], IncludeAwaitingExpenses: IncludeAwaitingExpenses == true,
      SeparatePendingCards: SeparatePendingCards ?? false,
      PendingScope: PendingScope, TrialNet: net,
      DistinctTrial: true)
    let updated: FundingPreview = try await API.request(
      "consult/funding", body: JSONEncoder().encode(input))
    guard updated.Version == Version, updated.DistinctTrial == true, updated.TrialNet == net,
      updated.AvailableFrom == AvailableFrom, updated.PendingScope == PendingScope,
      (updated.IncludeAwaitingExpenses == true) == (IncludeAwaitingExpenses == true)
    else { throw API.Issue("資金繰りを再読み込みしてください。") }
    return updated
  }
  static func preview(
    _ cash: Cash, _ available: Date?, _ drafts: [TransferDraft], _ income: [IncomeDraft],
    excludeAll: Bool = false, separateCards: Bool = false, scope: CardMonth? = nil,
    includeExpenses: Bool = false, trial: String = ""
  ) async throws
    -> FundingPreview
  {
    if includeExpenses && (cash.AwaitingExpenses == nil || separateCards || scope != nil) {
      throw API.Issue("確認待ちの支出とカード別払いのどちらかを選んでください。")
    }
    var used = Set<String>()
    var moves = [Move]()
    for draft in drafts {
      guard let b = cash.eligible.first(where: { $0.ID == draft.budgetID }),
        used.insert(b.ID).inserted,
        let amount = Int(draft.amount), amount > 0, amount <= b.remaining, let fee = Int(draft.fee),
        fee >= 0, fee <= Int.max - amount, stamp(draft.payment) > b.last(cash.start),
        stamp(draft.payment) <= cash.end
      else { throw API.Issue("各予算は一度だけ選び、残額以内の金額と元の支払いより後の引落日を指定してください。") }
      moves.append(Move(BudgetID: b.ID, Payment: stamp(draft.payment), Amount: amount, Fee: fee))
    }
    var delays = [Delay]()
    for item in (excludeAll ? [] : income) {
      let date = item.exclude ? "" : stamp(item.date)
      guard item.exclude || (date > item.income.Date && date <= cash.end) else {
        throw API.Issue("元の入金予定より後で、予測期間内の日を選んでください。")
      }
      delays.append(Delay(FactID: item.id, Date: date, Exclude: item.exclude))
    }
    let net = Int(trial)
    if !trial.isEmpty {
      guard let net, (1...999_999_999).contains(net), let available,
        stamp(available) >= cash.start, stamp(available) <= cash.end
      else { throw API.Issue("予測期間内の入金日と、1〜999,999,999円の手取り額を指定してください。") }
    }
    let req = Input(
      Version: cash.Version, AvailableFrom: available.map(stamp) ?? "",
      ExcludeEstimatedIncome: excludeAll, Delays: delays, Moves: moves,
      IncludeAwaitingExpenses: includeExpenses,
      SeparatePendingCards: separateCards, PendingScope: separateCards ? scope : nil, TrialNet: net
    )
    let result: FundingPreview = try await API.request(
      "consult/funding", body: JSONEncoder().encode(req))
    guard result.Version == cash.Version, result.PendingScope == req.PendingScope,
      (result.IncludeAwaitingExpenses == true) == includeExpenses else {
      throw API.Issue("資金繰りを再読み込みしてください。")
    }
    return result
  }
}
