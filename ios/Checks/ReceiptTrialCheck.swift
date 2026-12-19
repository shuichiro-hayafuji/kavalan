import CryptoKit
import Foundation

// 架空の固定画像のみ。読み取り内容や画像を外部に送らない。
@main
struct ReceiptTrialCheck {
  struct Expected: Decodable {
    let sha256, date, clock: String
    let names: [String]
    let prices: [Int]
    let total: Int
  }

  static func main() throws {
    let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
      .appendingPathComponent("receipt-trial")
    let expected = try JSONDecoder().decode(
      [Expected].self, from: Data(contentsOf: root.appendingPathComponent("expected.json")))
    precondition(expected.count == 6)
    var failed = 0
    var matched = 0
    var unreadable = 0
    for (index, answer) in expected.enumerated() {
      let image = try Data(contentsOf: root.appendingPathComponent("\(index).png"))
      let hash = SHA256.hash(data: image).map { String(format: "%02x", $0) }.joined()
      precondition(hash == answer.sha256 && answer.names.count == answer.prices.count)
      let start = ProcessInfo.processInfo.systemUptime
      do {
        let r = try ReceiptReading.recognize(image)
        let ms = Int((ProcessInfo.processInfo.systemUptime - start) * 1000)
        if r.items.isEmpty && r.total == nil && r.date == nil && r.clock == nil {
          unreadable += 1
          print(index, "ms", ms, "unreadable")
          continue
        }
        let date = r.date == answer.date
        let clock = r.clock == answer.clock
        let names = r.items.map(\.name) == answer.names
        let prices = r.items.map(\.price) == answer.prices
        let total = r.total == answer.total
        if date && clock && names && prices && total { matched += 1 }
        print(index, "ms", ms, "date", date, "clock", clock, "names", names, "prices", prices, "total", total)
      } catch {
        failed += 1
        print(index, "execution-failed")
      }
    }
    #if targetEnvironment(simulator)
    let platform = "iOS-Simulator"
    #elseif os(macOS)
    let platform = "macOS"
    #else
    #error("This fixture is for macOS or the iOS Simulator only")
    #endif
    print("engine=Vision platform=\(platform) external_image_requests=0 contract_cost=unknown")
    print("matched", matched, "mismatched", expected.count - failed - matched - unreadable,
          "unreadable", unreadable, "failed", failed)
    if failed != 0 || matched != expected.count { exit(1) }
  }
}
