import Foundation

// 撮影を中止したときは保存候補を作らない。
func finishCapture(_ data: Data?, preview: (Data) -> Void) {
  if let data { preview(data) }
}

struct Day: Decodable {
  struct Photo: Decodable { let ID: String }
  let Date, Version: String
  let Revision, Grams: Int
  let Photos: [Photo]
}

struct Change: Encodable {
  let OperationID = UUID().uuidString
  let Date, OriginalDate: String
  let Revision, Grams: Int
  let Photo: Data?
}

private final class NoRedirect: NSObject, URLSessionTaskDelegate {
  func urlSession(
    _ session: URLSession, task: URLSessionTask,
    willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
    completionHandler: @escaping (URLRequest?) -> Void
  ) {
    completionHandler(nil)
  }
}

// 配布用の接続先はビルド設定で固定する。受信したURLや利用者入力からは選ばない。
struct OwnerConfiguration {
  let origin, iosClient, webClient, scheme: String

  init?(_ info: [String: Any]) {
    guard let host = info["KavalanHost"] as? String, host.utf8.count <= 253,
      host.wholeMatch(of: /([a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}/) != nil,
      !host.hasSuffix(".local"), !host.hasSuffix(".localhost"),
      let ios = info["GIDClientID"] as? String, let web = info["GIDServerClientID"] as? String,
      ios != web,
      [ios, web].allSatisfy({ $0.wholeMatch(of: /[0-9]+-[a-z0-9\-]+\.apps\.googleusercontent\.com/) != nil }),
      let types = info["CFBundleURLTypes"] as? [[String: Any]], types.count == 1,
      let urls = types.first?["CFBundleURLSchemes"] as? [String],
      urls == [ios.split(separator: ".").reversed().joined(separator: ".")]
    else { return nil }
    origin = "https://" + host
    iosClient = ios
    webClient = web
    scheme = urls[0]
  }
}

enum API {
  static let configuration = OwnerConfiguration(Bundle.main.infoDictionary ?? [:])
  #if KAVALAN_SWIFT_CHECK || (DEBUG && targetEnvironment(simulator))
    static let ownerBuild = false
  #else
    static let ownerBuild = true
  #endif
  #if KAVALAN_SWIFT_CHECK
    static let origin: String = {
      guard let value = ProcessInfo.processInfo.environment["KAVALAN_CHECK_PORT"],
        let port = UInt16(value), port > 0
      else { preconditionFailure("結合テスト用のポートが必要です。") }
      return "http://127.0.0.1:" + String(port)
    }()
  #elseif DEBUG && targetEnvironment(simulator)
    static let origin = ProcessInfo.processInfo.arguments.contains("-local-integration")
      ? "https://127.0.0.1:19443" : "http://127.0.0.1:18471"
  #else
    static let origin = configuration?.origin ?? "https://unconfigured.invalid"
  #endif
  #if DEBUG && targetEnvironment(simulator)
    static let ownerDemo = ProcessInfo.processInfo.arguments.contains("-owner-demo")
      || ProcessInfo.processInfo.arguments.contains("-local-integration")
  #else
    static let ownerDemo = false
  #endif
  static var ownerSession: Bool { ownerDemo || ownerBuild }
  static let sessionEnded = Notification.Name("KavalanOwnerSessionEnded")
  private static let ownerClient: URLSession = {
    let config = URLSessionConfiguration.ephemeral
    config.urlCache = nil
    config.timeoutIntervalForRequest = 15
    return URLSession(configuration: config, delegate: NoRedirect(), delegateQueue: nil)
  }()

  static func permits(_ url: URL) -> Bool {
    url.absoluteString.hasPrefix(origin + "/v1/") && url.standardized.absoluteString.hasPrefix(origin + "/v1/")
      && url.fragment == nil && (!ownerBuild || configuration != nil)
  }

  static func data(for request: URLRequest) async throws -> (Data, URLResponse) {
    guard let url = request.url, permits(url) else { throw Issue("接続先を確認してください。") }
    guard ownerDemo || ownerBuild else { return try await URLSession.shared.data(for: request) }
    var req = request
    req.setValue("ios", forHTTPHeaderField: "X-Kavalan-Client")
    let result = try await ownerClient.data(for: req)
    if let response = result.1 as? HTTPURLResponse, response.statusCode == 401,
      response.value(forHTTPHeaderField: "X-Kavalan-Session") == "required" {
      await MainActor.run { NotificationCenter.default.post(name: sessionEnded, object: nil) }
    }
    return result
  }

  static func photo(_ url: URL) async throws -> Data {
    let (bytes, response) = try await data(for: URLRequest(url: url))
    guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw Issue("写真を開けませんでした。") }
    return bytes
  }
  static let endpoint = origin + "/v1/day"
  struct Issue: LocalizedError {
    let errorDescription: String?
    let conflict: Bool
    init(_ text: String, conflict: Bool = false) {
      errorDescription = text
      self.conflict = conflict
    }
  }
  static func read(_ date: String) async throws -> Day {
    let (data, response) = try await API.data(for: URLRequest(url: URL(string: endpoint + "?date=" + date)!))
    guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw Issue("記録を読み込めませんでした。") }
    return try JSONDecoder().decode(Day.self, from: data)
  }
  static func save(_ change: Change) async throws {
    var req = URLRequest(url: URL(string: endpoint)!)
    req.httpMethod = "POST"
    req.setValue(origin, forHTTPHeaderField: "Origin")
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    req.httpBody = try JSONEncoder().encode(change)
    let (_, response) = try await API.data(for: req)
    switch (response as? HTTPURLResponse)?.statusCode {
    case 200: return
    case 409: throw Issue("記録が更新されたか、登録済みです。最新の記録を確認してください。")
    case 422: throw Issue("入力値または写真の形式を確認してください。")
    default: throw URLError(.badServerResponse)
    }
  }
}

private func diaryFormatter() -> DateFormatter {
  let f = DateFormatter()
  f.locale = Locale(identifier: "en_US_POSIX")
  f.timeZone = .current
  f.dateFormat = "yyyy-MM-dd"
  return f
}

func stamp(_ date: Date) -> String { diaryFormatter().string(from: date) }

func diaryDate(_ key: String) -> Date? {
  let formatter = diaryFormatter()
  guard let value = formatter.date(from: key), formatter.string(from: value) == key else {
    return nil
  }
  return value
}

func adjacentWeek(_ date: Date, offset: Int) -> Date? {
  var calendar = Calendar(identifier: .gregorian)
  calendar.timeZone = .current
  guard let next = calendar.date(byAdding: .weekOfYear, value: offset, to: date) else { return nil }
  let key = stamp(next)
  return key.count == 10 && key >= "0002-01-01" && key <= "9998-12-31" ? next : nil
}

extension API {
  struct Problem: Decodable {
    let Line: Int
    let Reason: String
  }

  static func request<T: Decodable>(_ path: String, body: Data? = nil, simulatorKey: String? = nil)
    async throws -> T
  {
    guard let url = URL(string: origin + "/v1/" + path), permits(url) else {
      throw Issue("接続先を確認してください。")
    }
    var request = URLRequest(url: url)
    if let body {
      request.httpMethod = "POST"
      request.httpBody = body
      request.setValue(origin, forHTTPHeaderField: "Origin")
      request.setValue("application/json", forHTTPHeaderField: "Content-Type")
    }
    if ownerSession && path == "consult/chat" && body != nil {
      guard simulatorKey == nil else { throw Issue("本人用の相談には一時コードを使えません。") }
      request.setValue("chatgpt", forHTTPHeaderField: "X-Kavalan-Plan")
      request.timeoutInterval = 50
    }
    if let simulatorKey {
      guard
        ["consult/chat", "consult/reply", "facts/extract", "facts/recurring-extract", "facts/balance-extract"]
          .contains(path),
        body != nil, !simulatorKey.isEmpty
      else {
        throw Issue("この操作には一時接続を使えません。")
      }
      request.setValue("chatgpt", forHTTPHeaderField: "X-Kavalan-Plan")
      request.setValue(simulatorKey, forHTTPHeaderField: "X-Kavalan-Simulator")
    }
    let pairing = path == "plan/simulator/connect" || path == "plan/simulator/connect-facts"
    let data: Data
    let response: URLResponse
    if pairing || simulatorKey != nil {
      guard !ownerSession else { throw Issue("本人用アプリではシミュレータ用の接続を使えません。") }
      let config = URLSessionConfiguration.ephemeral
      config.httpShouldSetCookies = false
      config.httpCookieStorage = nil
      let client = URLSession(configuration: config, delegate: NoRedirect(), delegateQueue: nil)
      defer { client.finishTasksAndInvalidate() }
      (data, response) = try await client.data(for: request)
      if (response as? HTTPURLResponse)?.statusCode == 401 {
        throw Issue(pairing ? "コードを確認するか、Macで再発行してください。" : "接続が切れました。Macでコードを再発行してください。")
      }
    } else {
      (data, response) = try await API.data(for: request)
    }
    switch (response as? HTTPURLResponse)?.statusCode {
    case 200: return try JSONDecoder().decode(T.self, from: data)
    case 401: throw Issue("接続状態を確認してください。")
    case 404: throw Issue("相談や候補の期限が切れています。最新の記録を確認してください。")
    case 429: throw Issue("利用上限に達しました。時間をおいてお試しください。")
    case 504 where path == "consult/chat": throw Issue("回答が制限時間に間に合いませんでした。")
    case 409 where path == "day/trial": throw Issue("週の判断が変わりました。最新の履歴を確認してください。", conflict: true)
    case 409: throw Issue("記録が更新されました。最新の内容を確認してください。", conflict: true)
    case 412 where path == "day/preview": throw Issue("活動がすべて休止中です。期間を確認してください。")
    case 412 where path == "day/trial": throw Issue("この日は休止中です。活動の方針を確認してください。")
    case 422:
      if path == "day/lines" { throw Issue("空き時間と活動を1行ずつ入力し、時間帯の重なりや空行を確認してください。") }
      if path == "day/task-line" { throw Issue("タスクを1件、400文字以内の1行で入力してください。") }
      if path == "day/preview" { throw Issue("空き時間と固定枠、活動名の重複や時間の重なりを確認してください。") }
      if path == "day/trial" { throw Issue("空き時間と対象日の予算を確認してください。") }
      if path == "facts/statement" || path == "facts/csv" || path == "facts/monthly"
        || path == "facts/monthly/card" || path == "facts/monthly/review"
      {
        if let problem = try? JSONDecoder().decode(Problem.self, from: data) {
          if path == "facts/monthly/card" { throw Issue(problem.Reason) }
          throw Issue(String(problem.Line) + "行目　" + problem.Reason)
        }
        if path == "facts/monthly/review" { throw Issue("次の利用日、金額、カードの引落日と重複を確認してください。") }
        throw Issue("明細の内容を確認してください。")
      }
      if path == "facts/recurring-extract" { throw Issue("継続予定を1件、短い1行で入力してください。") }
      if path == "facts/lines" || path == "facts/extract" {
        throw Issue("1行300文字、空行を除いて10件まで入力できます。全体は空行を含めて1500文字以内にしてください。")
      }
      if path == "facts/rematch" { throw Issue("ほかの照合や購入の支払元と矛盾します。明細を確認してください。") }
      if path == "facts/balance-input" || path == "facts/balance-extract" {
        throw Issue("残高の説明は300文字以内で入力してください。")
      }
      if path == "facts/basis" {
        if let flags = try? JSONDecoder().decode([String: Bool].self, from: data),
          flags["ExtensionBlocked"] == true
        {
          throw Issue("期間を延長できません。継続予定と銀行明細の重複や件数を確認するか、延長をオフにしてください。")
        }
        throw Issue("基準日時と残高への反映状況を確認してください。")
      }
      if path == "facts/confirm" { throw Issue("候補を反映できません。最新の記録を確認してください。") }
      if path == "facts/schedule" { throw Issue("利用期間と例外の年月、決済日、請求の内訳と重複を確認してください。") }
      if path == "facts/review" { throw Issue("日付、金額、重複の有無、食事の場合は残量も確認してください。") }
      if path == "confirm" { throw Issue("この予算案を適用できません。最新の予算を確認してください。") }
      if path == "health/estimate" { throw Issue("試算対象外です。身長と直近7日の測定を確認してください。") }
      if path == "consult/funding" { throw Issue("振り替える金額と手数料、引落日を確認してください。") }
      if path.hasPrefix("week/") { throw Issue("対象の週と入力内容を確認してください。") }
      if path == "day" { throw Issue("目標と範囲を確認してください。") }
      throw Issue("食事区分の重複、残量、購入日や引落日を確認してください。")
    default: throw URLError(.badServerResponse)
    }
  }
}

struct DiaryCorrection: Decodable {
  struct Option: Decodable { let Key, Label: String }
  let Applied: Bool
  let Message: String
  let Options: [Option]?
  struct Input: Encodable {
    let Date, Version, Text, Target: String
    let Revision: Int
  }
  static func submit(_ day: Day, _ text: String, target: String = "") async throws
    -> DiaryCorrection
  {
    let body = Input(
      Date: day.Date, Version: day.Version, Text: text, Target: target, Revision: day.Revision)
    return try await API.request("corrections", body: JSONEncoder().encode(body))
  }
}

// セッションの開始と確定は本人用・検証用ともに同じ経路を通す。
enum OwnerLogin {
  enum LoginError: Error { case sessionExists }
  private struct Start: Decodable { let Nonce: String }
  private static func submit(_ path: String, _ body: Data, status: Int = 204) async throws -> Data {
    var request = URLRequest(url: URL(string: API.origin + "/v1/" + path)!)
    request.httpMethod = "POST"
    request.setValue("application/json", forHTTPHeaderField: "Content-Type")
    request.setValue(API.origin, forHTTPHeaderField: "Origin")
    request.httpBody = body
    let (data, response) = try await API.data(for: request)
    guard (response as? HTTPURLResponse)?.statusCode == status
    else { throw URLError(.badServerResponse) }
    return data
  }

  @MainActor static func begin(credential: (String) async throws -> String) async throws {
    let start: Start
    do {
      start = try await API.request("login/start", body: Data("{}".utf8))
    } catch let issue as API.Issue where issue.conflict {
      throw LoginError.sessionExists
    }
    guard start.Nonce.wholeMatch(of: /[a-zA-Z0-9_-]{43}/) != nil else { throw URLError(.badServerResponse) }
    let token = try await credential(start.Nonce)
    try Task.checkCancellation()
    guard !token.isEmpty, token.utf8.count <= 16384 else { throw URLError(.badServerResponse) }
    _ = try await submit("login/finish", JSONEncoder().encode(token))
  }

  static func logout() async throws {
    _ = try await submit("logout", Data("{}".utf8))
  }

  #if DEBUG && targetEnvironment(simulator)
  @MainActor static func login(_ account: String) async throws {
    guard API.ownerDemo else { throw URLError(.badURL) }
    try await begin { nonce in
      let body = try JSONEncoder().encode(["nonce": nonce, "account": account])
      let credential = try await submit("mock-account", body, status: 200)
      return String(decoding: credential, as: UTF8.self)
    }
  }
  #endif
}
