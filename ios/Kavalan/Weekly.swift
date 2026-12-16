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
