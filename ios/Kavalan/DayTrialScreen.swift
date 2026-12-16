import SwiftUI

struct DayTrialScreen: View {
  let choice: WeekDecision
  let revision: Int
  let range: ClosedRange<Date>
  @State private var date: Date
  @State private var start = ""
  @State private var end = ""
  @State private var result: DayTrial?
  @State private var busy = false
  @State private var message = ""
  @FocusState private var typing: Bool

  init(choice: WeekDecision, revision: Int, range: ClosedRange<Date>) {
    self.choice = choice
    self.revision = revision
    self.range = range
    _date = State(initialValue: range.lowerBound)
  }

  private func minutes(_ value: String) -> Int? {
    guard value.count == 4, value.allSatisfy({ $0.isASCII && $0.isNumber }),
          let h = Int(value.prefix(2)), let m = Int(value.suffix(2)),
          h < 24, m < 60 else { return nil }
    return h * 60 + m
  }

  private var free: DayTrial.Slot? {
    guard let from = minutes(start), let to = minutes(end), from < to else { return nil }
    return .init(Start: from, End: to)
  }

  private func clock(_ n: Int) -> String { String(format: "%02d:%02d", n / 60, n % 60) }

  var body: some View {
    Form {
      let input = choice.Advice.Input
      Section("採用した活動") {
        Text("\(input.Title) ・ \(input.Minutes)分")
        if input.Cost > 0 { Text("\(input.Category) ・ 1回 \(input.Cost)円") }
        Text("外部カレンダーは未接続です。試算は予定や家計に登録されません。")
        DatePicker("対象日", selection: $date, in: range, displayedComponents: .date)
      }
      Section("予定を除いた空き時間") {
        Text("24時間表記で、午前9時なら0900と入力してください。")
        TextField("開始時刻", text: $start).keyboardType(.numberPad).focused($typing)
        TextField("終了時刻", text: $end).keyboardType(.numberPad).focused($typing)
        Button("この日の予定を試算") {
          guard let free else { return }
          typing = false
          Task { await run(free) }
        }.disabled(free == nil)
      }
      if busy { ProgressView() }
      if !message.isEmpty { Text(message) }
      if let result {
        Section("試算結果（未登録）") {
          ForEach(result.Review.Events, id: \.ID) { event in
            Text(clock(event.When.Start) + " 〜 " + clock(event.When.End) + "　" + event.Title)
          }
          ForEach(result.Budget ?? [], id: \.Category) { item in
            Text("\(item.Category)の残り \(item.Amounts.Remaining)円。今回の見込み \(item.Amounts.Estimate)円。")
            Text(item.Exceeds ? "\(item.Amounts.Over)円超過します。" : "予算内です。")
          }
        }
      }
    }
    .disabled(busy)
    .navigationTitle("1日分の試算")
    .toolbar { if typing { Button("入力完了") { typing = false } } }
    .onChange(of: [start, end, stamp(date)]) { result = nil; message = "" }
  }

  private func run(_ free: DayTrial.Slot) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    result = nil
    message = ""
    do {
      result = try await DayTrial.check(choice, revision: revision, date: stamp(date), free: free)
    } catch { message = error.localizedDescription }
  }
}
