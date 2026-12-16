import Foundation

struct WeekReport: Decodable {
  let Start, End, Reflection: String
  let Revision, Count, MealDays, KnownDays, CompleteDays, Weights, Average: Int
  let Spent, Kcal, Planned, Missed: Int
  let Covered: Bool

  static func read(_ date: String) async throws -> WeekReport {
    try await API.request("week/review", body: JSONEncoder().encode(["Date": date]))
  }

  struct Note: Encodable {
    let Date, Reflection: String
    let Revision: Int
    let OperationID: String

    init(_ report: WeekReport, text: String) {
      Date = report.Start
      Reflection = text
      Revision = report.Revision
      OperationID = UUID().uuidString
    }

    func save() async throws -> WeekReport {
      try await API.request("week/reflection", body: JSONEncoder().encode(self))
    }
  }
}

struct WeekActivity: Codable, Equatable {
  let Start: String
  var Title = "", Category = ""
  var Desired = 2, Minutes = 30, Free = 0, WeekendMorning = 0, Cost = 0
}

struct WeekPolicy: Codable, Equatable {
  var Reason: String
  let From: String
  var Through = "", Window = "any", Limit = 2
}

struct WeekSuggestion: Decodable {
  let Input: WeekActivity
  let End, Missing: String
  let Existing, Other, Paused, Available, Maximum, Suggested: Int
  let Remaining: Int?
  let Rule: WeekPolicy?
}

struct WeekDecision: Decodable {
  let Advice: WeekSuggestion
  let Action, Reason: String
  let Count: Int
  let Shared: WeekPolicy?
}

struct WeekOptions: Decodable {
  let Revision: Int
  let Past: [WeekDecision]?
  let Rule: WeekPolicy?
  let Categories: [String]?
  let Advice: WeekSuggestion?
  let Digest: String

  enum Query: String { case choices, categories, propose }
  enum Decision: String, Encodable { case skip, edit, accept }

  static func read(_ query: Query, _ input: WeekActivity) async throws -> WeekOptions {
    try await API.request("week/" + query.rawValue, body: JSONEncoder().encode(["Input": input]))
  }

  func decide(_ action: Decision, count: Int, reason: String, shared: WeekPolicy?) async throws {
    struct Selection: Encodable {
      let Input: WeekActivity
      let Revision, Count: Int
      let Action: Decision
      let Reason, Digest: String
      let Rule: WeekPolicy?
    }
    guard let advice = Advice, !Digest.isEmpty else { throw API.Issue("もう一度案を作ってください。") }
    let selection = Selection(Input: advice.Input, Revision: Revision, Count: count,
                              Action: action, Reason: reason, Digest: Digest, Rule: shared)
    let _: WeekOptions = try await API.request("week/choose", body: JSONEncoder().encode(selection))
  }

  func correct(_ input: WeekActivity, rule: WeekPolicy) async throws {
    struct Correction: Encodable {
      let Input: WeekActivity
      let Revision: Int
      let Rule: WeekPolicy
    }
    let change = Correction(Input: input, Revision: Revision, Rule: rule)
    let _: WeekOptions = try await API.request("week/rule", body: JSONEncoder().encode(change))
  }
}

struct ActivityPreferences: Codable {
  struct Rule: Codable, Equatable {
    let Title, Start, End, Mode: String
  }
  let Revision: Int
  let Rules: [Rule]?

  static func read() async throws -> Self {
    try await API.request("day/preferences", body: Data("{}".utf8))
  }

  func replacing(_ rules: [Rule]) async throws -> Self {
    let change = ActivityPreferences(Revision: Revision, Rules: rules)
    return try await API.request("day/save-preferences", body: JSONEncoder().encode(["Preferences": change]))
  }
}

struct DayTrial: Decodable {
  struct Slot: Codable {
    let Start, End: Int
  }
  struct ReviewData: Decodable {
    struct Event: Decodable {
      let ID, Title: String
      let When: Slot
    }
    let Events: [Event]
  }
  struct Assessment: Decodable {
    struct Values: Decodable { let Remaining, Estimate, Over: Int }
    let Category: String
    let Exceeds: Bool
    let Amounts: Values
  }
  let Date: String
  let ExternalCalendarRead: Bool
  let Review: ReviewData
  let Budget: [Assessment]?

  private struct Input: Encodable {
    struct DayData: Encodable {
      struct Activity: Encodable {
        let Title: String
        let Minutes: Int
        let Priority = "medium"
      }
      let Date: String
      let Free: [Slot]
      let Activities: [Activity]
    }
    struct Cost: Encodable {
      let ID, Category: String
      let Yen: Int
    }
    let Day: DayData
    var Costs: [Cost]?
    let Details = true
  }

  static func check(_ choice: WeekDecision, revision: Int, date: String, free: Slot) async throws -> Self {
    let activity = choice.Advice.Input
    guard choice.Count > 0, date >= activity.Start, date <= choice.Advice.End,
          diaryDate(date) != nil else { throw API.Issue("採用した活動と対象日を確認してください。") }
    let history = try await WeekOptions.read(.choices, activity)
    guard history.Revision == revision,
          history.Past?.last(where: { $0.Advice.Input.Title == activity.Title })?.Count == choice.Count
    else { throw API.Issue("判断履歴が変わりました。最新の履歴を確認してください。", conflict: true) }
    let item = Input.DayData.Activity(Title: activity.Title, Minutes: activity.Minutes)
    var request = Input(Day: .init(Date: date, Free: [free], Activities: [item]))
    func run() async throws -> Self {
      let result: DayTrial = try await API.request("day/trial", body: JSONEncoder().encode(request))
      guard result.Date == date, result.Review.Events.count == 1,
            result.Review.Events.first?.Title == activity.Title else { throw API.Issue("対象日と活動を確認してください。") }
      return result
    }
    let initial = try await run()
    guard activity.Cost > 0 else { return initial }
    request.Costs = [.init(ID: initial.Review.Events[0].ID, Category: activity.Category, Yen: activity.Cost)]
    return try await run()
  }
}
