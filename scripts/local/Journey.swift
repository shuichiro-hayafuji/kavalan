import Foundation

@main struct Journey {
  static let date = "2032-02-13"
  struct Week: Decodable {
    let Revision, Weights, Average, MealDays, Kcal, Planned, Missed: Int
    let Reflection: String
  }
  struct Ticket: Decodable { let ID, Version: String }
  struct Card: Decodable {
    let ThreadID: String
    let Revision: Int
  }
  struct Thread: Decodable { let ThreadID: String }
  struct Answer: Decodable {
    let Revision: Int
    let Sources: [Source]
  }
  struct Source: Decodable { let Detail: String }
  struct Ack: Decodable {}
  static func post<T: Decodable>(_ path: String, _ value: [String: Any]) async throws -> T {
    print("Simulator", path)
    return try await API.request(path, body: JSONSerialization.data(withJSONObject: value))
  }
  static func review() async throws -> Week {
    try await post("week/review", ["Date": date, "Detail": "plans"])
  }
  static func correct() async throws {
    let week = try await review()
    precondition(week.Average == 54000 && week.Kcal == 320 && week.Reflection == "初回")
    let day = try await API.read(date)
    let change = Change(
      Date: date, OriginalDate: date, Revision: day.Revision, Grams: 53200, Photo: nil)
    try await API.save(change)
    let cash = try await Cash.load()
    precondition(cash.Required.Days.last?.Closing == 1249)
    let row: [String: Any] = [
      "Select": true, "Evidence": ["Source": "fixture"],
      "Fact": [
        "ID": "credit", "Category": "入金", "Date": "2032-02-20", "Confidence": "confirmed",
        "Yen": 1250,
      ] as [String: Any],
    ]
    let meal: [String: Any] = [
      "ID": "morning", "ItemID": "fruit", "Date": date, "Slot": "朝", "Units": 500,
    ]
    let draft: Ticket = try await post(
      "facts/review", ["Version": cash.Version, "Rows": [row], "Food": ["Meals": [meal]]])
    let body = ["ID": draft.ID, "Version": draft.Version, "OperationID": "phone-input"]
    for _ in 0..<2 {
      let _: Ack = try await post("facts/confirm", body)
    }
    let history = try await OwnerCalendar.history()
    guard history.count == 1, let (key, plan) = history.first,
      let id = plan.Preview.Review.Events.first?.ID
    else { exit(1) }
    _ = try await OwnerCalendar.setMissed(key: key, record: plan, id: id, missed: true)
    let current = try await review()
    let _: Week = try await post(
      "week/reflection",
      [
        "Date": date, "OperationID": "phone-note",
        "Revision": current.Revision, "Reflection": "訂正済み",
      ])
    let thread: Thread = try await post("threads", [:])
    let reply: Answer = try await post(
      "consult/chat", ["ThreadID": thread.ThreadID, "Question": date + "の食事を教えて"])
    precondition(reply.Revision == 1 && reply.Sources.contains { $0.Detail.contains("160 kcal") })
  }
  static func run() async throws {
    guard API.origin == "https://127.0.0.1:19443" else { exit(1) }
    try await denied()
    try await OwnerLogin.login("owner")
    if CommandLine.arguments.last == "device" {
      try await deviceChat()
      try await OwnerLogin.logout()
      try await denied()
      return
    }
    let update = CommandLine.arguments.last == "correct"
    let calendar = try await OwnerCalendar.history()
    guard calendar.count == 1, let saved = calendar.values.first else { preconditionFailure() }
    precondition(saved.Preview.removals.map(\.Title) == ["片付け"])
    precondition(saved.Preview.additions.map(\.Title) == ["連絡"])
    precondition(saved.Tasks?.Writes.map(\.Outcome) == ["confirmed"])
    precondition(saved.Events.deletion(0) == "削除確認済み" && !saved.retry)
    precondition(saved.Missed?.isEmpty != false)
    if update { try await correct() }
    let summary = try await review()
    precondition(
      summary.Weights == 1 && summary.Average == 53200 && summary.MealDays == 1
        && summary.Kcal == 160)
    precondition(
      summary.Reflection == "訂正済み" && summary.Planned == 1 && summary.Missed == (update ? 1 : 0))
    let cash = try await Cash.load()
    precondition(cash.Required.Days.last?.Closing == 1299)
    let cards: [Card] = try await API.request("consult/sessions")
    precondition(cards.count == 1 && cards[0].Revision == (update ? 1 : 2))
    if !update {
      let inspection = try await DestinationInspection.load()
      precondition(inspection.Configured)
      for row in [inspection.Calendar, inspection.ToDo] {
        precondition(row.Read == "読み取り可" && row.Target == "指定先と一致")
        precondition(row.Permission.hasSuffix("（許可なし）"))
      }
      let canWriteCalendar = await OwnerCalendar.available()
      let canWriteTasks = await OwnerTask.available()
      precondition(!canWriteCalendar && !canWriteTasks)
      precondition(inspection.canLink)
      try await inspection.disconnect()
      let after = try await DestinationInspection.load()
      precondition(!after.Configured)
      print("Owner Simulator shared Microsoft permissions and disconnect OK")
    }
    try await OwnerLogin.logout()
    try await denied()
    print("Owner Simulator journey OK")
  }
  static func denied() async throws {
    let (_, response) = try await API.data(
      for: URLRequest(url: URL(string: API.origin + "/v1/cashflow")!))
    guard (response as? HTTPURLResponse)?.statusCode == 401 else { exit(1) }
  }
  static func main() async {
    do { try await run() } catch {
      print(error.localizedDescription)
      exit(1)
    }
  }
}

extension Journey {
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

  // Webで始めた相談をアプリと同じ処理で再開する。モデルの推論だけは固定応答を使う。
  static func deviceChat() async throws {
    let cash = try await Cash.load()
    let cards = try await BudgetChat.recent(version: cash.Version)
    guard cards.count == 1, cards[0].Revision == 1 else { exit(1) }
    let chat = try cards[0].resume(version: cash.Version)
    try await chat.verifyOwner(version: cash.Version)
    let requestID = UUID().uuidString
    async let answer = chat.ask("食費の案をもう一度試算", requestID: requestID, expectedVersion: cash.Version)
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
        task.Turn.Version == cash.Version, task.Turn.Question == "食費の案をもう一度試算",
        task.Turn.Previous?.isEmpty == false, (task.Turn.History ?? []).count == step
      else { throw API.Issue("相談の引き継ぎを確認できません。") }
      previousID = task.ID
      let output: String
      if step == 0 {
        output = #"{"Preview":{"Version":"trial","Changes":[{"ID":"food","Limit":400}]}}"#
      } else {
        guard task.Turn.History?.first?.Result.contains("Differences") == true else { exit(1) }
        output = #"{"Answer":"食費の試算を確認しました"}"#
      }
      _ = try await exchange("reply", ["RequestID": requestID, "ID": task.ID, "Output": output])
    }
    let next = try await answer
    guard let reply = next.last, reply.Revision == 2, reply.Disclosure?.Route == "demo",
      let result = reply.Proposals?.first?.Result, result.Differences.count == 1,
      result.Differences[0].Category == "食費", result.Differences[0].Before == 300,
      result.Differences[0].After == 400, result.Current.Forecast.Days.last?.Closing == 600,
      result.Proposed.Forecast.Days.last?.Closing == 500
    else { throw API.Issue("ブラウザでの試算と一致しません。") }
    let current = try await Cash.load()
    precondition(current.Version == cash.Version && current.Planned.Days.last?.Closing == 600)
    print("Simulator device consultation and unchanged budget OK")
  }
}
