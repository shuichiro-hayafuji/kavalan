import Foundation
import ImageIO
import Vision

struct ReceiptReading {
  struct Line {
    let name: String
    let price: Int
  }
  var items: [Line] = []
  var total: Int?
  var date: String?
  var clock: String?
  var uncertain = 0

  static func recognize(_ image: Data) throws -> ReceiptReading {
    let request = VNRecognizeTextRequest()
    request.recognitionLevel = .accurate
    request.recognitionLanguages = ["ja-JP", "en-US"]
    request.usesLanguageCorrection = true
    // 原画像のEXIF回転を考慮する。
    let source = CGImageSourceCreateWithData(image as CFData, nil)
    let metadata = source.flatMap {
      CGImageSourceCopyPropertiesAtIndex($0, 0, nil) as? [CFString: Any]
    }
    let orientation =
      CGImagePropertyOrientation(rawValue: metadata?[kCGImagePropertyOrientation] as? UInt32 ?? 1)
      ?? .up
    let handler = VNImageRequestHandler(data: image, orientation: orientation)
    try handler.perform([request])
    let observations = (request.results ?? []).sorted { $0.boundingBox.midY > $1.boundingBox.midY }
    var rows: [[VNRecognizedTextObservation]] = []
    for item in observations {
      if let prior = rows.last?.first,
        abs(prior.boundingBox.midY - item.boundingBox.midY) < min(
          prior.boundingBox.height, item.boundingBox.height) * 0.55
      {
        rows[rows.count - 1].append(item)
      } else {
        rows.append([item])
      }
    }
    return parse(
      rows.map { row in
        let candidates = row.sorted { $0.boundingBox.minX < $1.boundingBox.minX }.compactMap {
          $0.topCandidates(1).first
        }
        guard candidates.count == row.count, candidates.allSatisfy({ $0.confidence >= 0.4 }) else {
          return ""
        }
        return candidates.map(\.string).joined(separator: " ")
      })
  }

  static func parse(_ rows: [String]) -> ReceiptReading {
    var result = ReceiptReading()
    var totals = [Int]()
    var footer = false
    var dates = Set<String>()
    var clocks = Set<String>()
    for raw in rows {
      let line = raw.precomposedStringWithCompatibilityMapping.trimmingCharacters(
        in: .whitespacesAndNewlines)
      let compact = line.filter { !$0.isWhitespace }
      if compact.isEmpty {
        result.uncertain += 1
        continue
      }
      if let m = line.firstMatch(of: /([0-9]{4})[年\/-]([0-9]{1,2})[月\/-]([0-9]{1,2})日?/) {
        let date = String(format: "%@-%02d-%02d", String(m.1), Int(m.2)!, Int(m.3)!)
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        if let parsed = f.date(from: date), f.string(from: parsed) == date { dates.insert(date) }
      }
      if let t = line.firstMatch(of: /(?:^|[^0-9])([01]?[0-9]|2[0-3]):([0-5][0-9])(?:$|[^0-9])/) {
        clocks.insert(String(format: "%02d:%@", Int(t.1)!, String(t.2)))
      }
      let total = ["合計", "総合計", "お買上計", "税込合計", "お支払額"].contains { compact.hasPrefix($0) }
      if total {
        footer = true
      } else if footer
        || [
          "小計", "消費税", "内税", "外税", "対象", "税率", "値引", "割引", "電話", "TEL", "レジ", "ポイント", "お預", "お釣",
          "現金", "クレジット", "カード", "会員",
        ].contains(where: compact.hasPrefix)
      {
        continue
      }
      guard
        let m = line.wholeMatch(
          of: /(.+?)(?:\s+[¥￥]?\s*|[¥￥]\s*)([0-9]{1,3}(?:,[0-9]{3})+|[0-9]{1,8})\s*円?\s*[*※]?/),
        let amount = Int(m.2.replacingOccurrences(of: ",", with: "")), amount > 0
      else {
        if total || compact.contains("円") || compact.contains("¥") { result.uncertain += 1 }
        continue
      }
      let name = m.1.trimmingCharacters(in: .whitespaces)
      if total {
        if ["合計", "総合計", "お買上計", "税込合計", "お支払額"].contains(name.filter { !$0.isWhitespace }) {
          totals.append(amount)
        } else {
          result.uncertain += 1
        }
        continue
      }
      guard name.count <= 64, name.contains(where: { $0.isLetter }),
        !name.contains(where: { "%:¥￥-".contains($0) }), !name.contains("年"), !name.contains("税"),
        !name.contains("合計"), result.items.count < 50
      else {
        result.uncertain += 1
        continue
      }
      result.items.append(Line(name: name, price: amount))
    }
    if totals.count == 1 { result.total = totals[0] }
    if dates.count == 1 { result.date = dates.first }
    if clocks.count == 1 { result.clock = clocks.first }
    return result
  }
}
