package dayplan

import (
	"encoding/json"
	"testing"
)

func TestChoicesLifecycle(t *testing.T) {
	var v Choices
	activity := WeekInput{Start: "2032-03-22", Title: "散歩", Desired: 2, Minutes: 30, Free: 90}
	choice := WeekChoice{Advice: WeekAdvice{Input: activity}, Action: "skip", Reason: "今回だけ"}
	if v.Record(0, choice) != nil || v.Rules != nil || v.Revision != 1 {
		t.Fatal(v)
	}
	reject := func(want error, action func() error) {
		t.Helper()
		before, _ := json.Marshal(v)
		got := action()
		after, _ := json.Marshal(v)
		if got != want || string(before) != string(after) {
			t.Fatalf("rejected change: %v, %s -> %s", got, before, after)
		}
	}
	reject(ErrChoicesChanged, func() error { return v.Record(0, choice) })
	reject(ErrPlan, func() error { return v.ReviseRule(1, activity.Title, nil) })
	rule := WeekRule{From: activity.Start, Reason: "休日の午前を空ける", Limit: 2, Window: "avoid"}
	choice.Shared = &rule
	reject(ErrPlan, func() error { return v.Record(1, choice) })
	choice.Reason = rule.Reason
	amount := int64(9)
	choice.Advice.Remaining = &amount
	choice.Advice.Rule = &rule
	if v.Record(1, choice) != nil || v.Rules[activity.Title] != rule {
		t.Fatal(v)
	}
	amount = 0
	rule.Window = "only"
	rule.Reason = "訂正"
	reject(ErrChoicesChanged, func() error { return v.ReviseRule(1, activity.Title, nil) })
	reject(ErrPlan, func() error { return v.ReviseRule(2, activity.Title, &WeekRule{}) })
	if v.ReviseRule(2, activity.Title, &rule) != nil || v.Rules[activity.Title] != rule {
		t.Fatal(v)
	}
	if v.ReviseRule(3, activity.Title, nil) != nil || len(v.Rules) != 0 || v.Revision != 4 || len(v.Records) != 2 {
		t.Fatal(v)
	}
	saved := v.Records[1]
	if saved.Shared.Window != "avoid" || saved.Advice.Rule.Window != "avoid" || *saved.Advice.Remaining != 9 {
		t.Fatal("採用時点の根拠が変わっています")
	}
}
