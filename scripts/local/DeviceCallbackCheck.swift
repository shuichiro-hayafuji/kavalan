#if DEBUG && (targetEnvironment(simulator) || (DEVICE_CHAT && os(macOS)))
import Foundation
import Network

// 架空の応答だけで、端末内のループバックに戻れるかを確認する。
// 実際の認可コードやトークンを取得・転送しない。
#if !APP_TRIAL && !DEVICE_CHAT
@main
#endif
struct DeviceCallbackCheck {
  static let queue = DispatchQueue(label: "Kavalan.deviceTrial")
  final class Trial: @unchecked Sendable {
    // 受信処理と一度限りの判定は同じ直列キューに限定する。
    let state = UUID().uuidString
    let listener: NWListener
    private var used = false
    let browser = DispatchSemaphore(value: 0)

    init() throws {
      let parameters = NWParameters.tcp
      parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
      listener = try NWListener(using: parameters)
    }

    func start() throws -> String {
      let ready = DispatchSemaphore(value: 0)
      listener.stateUpdateHandler = { status in
        switch status {
        case .ready, .failed: ready.signal()
        default: break
        }
      }
      listener.newConnectionHandler = { [weak self] conn in
        conn.start(queue: queue)
        self?.read(conn, Data())
      }
      listener.start(queue: queue)
      guard ready.wait(timeout: .now() + 5) == .success, let port = listener.port else {
        throw URLError(.cannotConnectToHost)
      }
      return "http://127.0.0.1:\(port.rawValue)/auth/callback"
    }

    private func read(_ conn: NWConnection, _ bytes: Data) {
      conn.receive(minimumIncompleteLength: 1, maximumLength: 4096) { [weak self] data, _, complete, error in
        guard let self, let data, error == nil, let port = listener.port,
          bytes.count + data.count <= 8192
        else { conn.cancel(); return }
        let request = bytes + data
        let text = String(decoding: request, as: UTF8.self)
        if !text.contains("\r\n\r\n") {
          if complete { conn.cancel() } else { read(conn, request) }
          return
        }
        let lines = text.components(separatedBy: "\r\n")
        let hosts = lines.filter { $0.lowercased().hasPrefix("host:") }
        let safari = lines.contains { $0.lowercased().hasPrefix("user-agent:") && $0.contains("Safari/") }
        #if APP_TRIAL
        if safari && lines.first == "GET /trial HTTP/1.1" && hosts == ["Host: 127.0.0.1:\(port.rawValue)"] {
          let body = "Local browser trial"
          let reply = "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: \(body.utf8.count)\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n" + body
          BrowserTrialApp.record("landing")
          conn.send(content: Data(reply.utf8), completion: .contentProcessed { _ in conn.cancel() })
          return
        }
        #endif
        let accepted = !used && lines.first == "GET /auth/callback?state=\(state)&trial=local HTTP/1.1"
          && hosts == ["Host: 127.0.0.1:\(port.rawValue)"]
        #if APP_TRIAL
        if safari && !accepted && lines.first?.hasPrefix("GET /auth/callback?") == true {
          BrowserTrialApp.record("rejected")
        }
        #endif
        if accepted { used = true }
        if accepted && safari {
          #if APP_TRIAL
          BrowserTrialApp.record("received")
          #endif
          browser.signal()
        }
        let status = accepted ? "204 No Content" : "400 Bad Request"
        let result = "HTTP/1.1 \(status)\r\nContent-Length: 0\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n"
        conn.send(content: Data(result.utf8), completion: .contentProcessed { _ in conn.cancel() })
      }
    }
  }

  static func main() async {
    let session = URLSession(configuration: .ephemeral)
    var previous = UUID().uuidString
    do {
      for _ in 0..<2 {
        let trial = try Trial()
        defer { trial.listener.cancel() }
        let url = try trial.start()
        for (state, expected) in [(previous, 400), (trial.state, 204), (trial.state, 400)] {
          guard let dest = URL(string: url + "?state=" + state + "&trial=local") else { exit(1) }
          if expected == 204 && CommandLine.arguments.contains("--browser") {
            FileHandle.standardOutput.write(Data(("OPEN " + dest.absoluteString + "\n").utf8))
            let received = await withCheckedContinuation { continuation in
              DispatchQueue.global().async {
                continuation.resume(returning: trial.browser.wait(timeout: .now() + 35) == .success)
              }
            }
            guard received else {
              print("Safari callback timed out")
              exit(1)
            }
            continue
          }
          var req = URLRequest(url: dest)
          req.timeoutInterval = 4
          let (_, reply) = try await session.data(for: req)
          guard (reply as? HTTPURLResponse)?.statusCode == expected else { exit(1) }
        }
        previous = trial.state
      }
      print("iOS simulator callback OK")
    } catch {
      print("iOS simulator callback failed")
      exit(1)
    }
  }
}
#endif
