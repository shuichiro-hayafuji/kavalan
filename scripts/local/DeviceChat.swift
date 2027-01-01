#if DEBUG && DEVICE_CHAT
import Foundation

// 端末内の架空の認可に成功した時だけ、Goから受け取った相談に操作を返す。
@main struct DeviceChat {
  struct Input: Decodable {
    struct Exchange: Decodable { let Result: String }
    let Version, Question: String
    let History: [Exchange]?
    let Previous: [String]?
  }

  static func main() async throws {
    let session = URLSession(configuration: .ephemeral)
    defer { session.invalidateAndCancel() }
    var previous = UUID().uuidString
    for round in 0...1 {
      let trial = try DeviceCallbackCheck.Trial()
      defer { trial.listener.cancel() }
      let callback = try trial.start()
      for (state, expected) in [(previous, 400), (trial.state, 204), (trial.state, 400)] {
        guard let url = URL(string: callback + "?state=" + state + "&trial=local") else { exit(1) }
        var request = URLRequest(url: url)
        request.timeoutInterval = 5
        let (_, response) = try await session.data(for: request)
        guard (response as? HTTPURLResponse)?.statusCode == expected else { exit(2) }
      }
      previous = trial.state
      for step in 0...1 {
        guard let line = readLine() else { exit(3) }
        let turn = try JSONDecoder().decode(Input.self, from: Data(line.utf8))
        guard turn.Version == "trial", turn.Question == "試算",
              (turn.History ?? []).count == step else { exit(4) }
        #if os(macOS)
        guard !(turn.Previous ?? []).isEmpty else { exit(5) }
        #else
        guard (turn.Previous ?? []).isEmpty == (round == 0) else { exit(6) }
        #endif
        if step == 0 {
          send(#"{"Preview":{"Version":"trial","Changes":[{"ID":"food","Limit":400}]}}"#)
        } else {
          guard turn.History?.first?.Result.contains("Differences") == true else { exit(7) }
          send(#"{"Answer":"ok"}"#)
        }
      }
    }
  }

  static func send(_ text: String) {
    FileHandle.standardOutput.write(Data((text + "\n").utf8))
  }
}
#endif
