import Foundation

@main struct WeeklyCheck {
  static func main() async throws {
    let week = try await WeekReport.read("2032-02-29")
    precondition(week.Start == "2032-02-23" && week.End == "2032-02-29")
    precondition(week.Weights == 0 && week.KnownDays == 0 && week.Reflection.isEmpty)
    let note = WeekReport.Note(week, text: "架空の振り返り")
    let saved = try await note.save()
    let replay = try await note.save()
    precondition(saved.Reflection == note.Reflection && replay.Revision == saved.Revision)
    do {
      _ = try await WeekReport.Note(week, text: "古い端末").save()
      fatalError("stale note")
    } catch let issue as API.Issue { precondition(issue.conflict) }
    let fresh = try await WeekReport.read(week.Start)
    precondition(fresh.Reflection == note.Reflection)
    let other = try await WeekReport.read("2032-03-01")
    precondition(other.Reflection.isEmpty)

    var activity = WeekActivity(Start: other.Start, Title: "架空の読書", Free: 90, WeekendMorning: 60)
    let blank = try await WeekOptions.read(.choices, activity)
    precondition(blank.Past == nil && blank.Rule == nil)
    _ = try await WeekOptions.read(.categories, activity)
    activity.Cost = 1
    activity.Category = "架空の未登録費目"
    let unknown = try await WeekOptions.read(.propose, activity)
    precondition(unknown.Advice?.Missing.isEmpty == false && unknown.Advice?.Remaining == nil)
    activity.Cost = 0
    activity.Category = ""
    let result = try await WeekOptions.read(.propose, activity)
    precondition(result.Advice?.Suggested == 2 && result.Advice?.Input == activity)
    var policy = WeekPolicy(Reason: "休日の午前は空ける", From: activity.Start, Window: "avoid")
    try await result.decide(.edit, count: 1, reason: policy.Reason, shared: policy)
    do {
      try await result.decide(.skip, count: 0, reason: "", shared: nil)
      fatalError("stale choice")
    } catch let issue as API.Issue { precondition(issue.conflict) }
    let history = try await WeekOptions.read(.choices, activity)
    precondition(history.Past?.count == 1 && history.Past?.first?.Shared == policy)
    precondition(history.Rule == policy && history.Past?.first?.Count == 1)
    policy.Window = "only"
    policy.Reason = "休日の午前を使う"
    try await history.correct(activity, rule: policy)
    let applied = try await WeekOptions.read(.propose, activity)
    precondition(applied.Advice?.Rule == policy && applied.Advice?.Available == 60)
    let book = try await ActivityPreferences.read()
    let pause = ActivityPreferences.Rule(Title: activity.Title, Start: activity.Start, End: "2032-03-07", Mode: "pause")
    let lower = ActivityPreferences.Rule(Title: activity.Title, Start: activity.Start, End: "", Mode: "low")
    let changed = try await book.replacing([lower, pause])
    do {
      _ = try await book.replacing([])
      fatalError("stale preference")
    } catch let issue as API.Issue { precondition(issue.conflict) }
    let restored = try await ActivityPreferences.read()
    precondition(restored.Revision == changed.Revision && restored.Rules == [lower, pause])
    let paused = try await WeekOptions.read(.propose, activity)
    precondition(paused.Advice?.Paused == 7 && paused.Advice?.Suggested == 0)
    _ = try await restored.replacing([lower])
    let resumed = try await WeekOptions.read(.propose, activity)
    precondition(resumed.Advice?.Paused == 0 && resumed.Advice?.Suggested == 2)
    let free = DayTrial.Slot(Start: 540, End: 600)
    let selected = history.Past![0]
    let current = try await WeekOptions.read(.choices, activity)
    let trial = try await DayTrial.check(selected, revision: current.Revision, date: activity.Start, free: free)
    precondition(!trial.ExternalCalendarRead && trial.Budget == nil)
    precondition(trial.Review.Events[0].When.Start == 540 && trial.Review.Events[0].When.End == 570)
    do {
      _ = try await DayTrial.check(selected, revision: current.Revision, date: "2032-03-08", free: free)
      fatalError("outside week")
    } catch is API.Issue {}
    let proposal = try await WeekOptions.read(.propose, activity)
    try await proposal.decide(.skip, count: 0, reason: "", shared: nil)
    do {
      _ = try await DayTrial.check(selected, revision: current.Revision, date: activity.Start, free: free)
      fatalError("stale choice")
    } catch let issue as API.Issue { precondition(issue.conflict) }
  }
}
