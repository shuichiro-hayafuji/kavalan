package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestWeekChoiceBounds(t *testing.T) {
	v := dayplan.WeekInput{Start: "2032-03-22", Title: "読書", Desired: 5, Minutes: 30, Free: 180, WeekendMorning: 90, Category: "本", Cost: 3}
	basis := ChoiceBasis{Choices: dayplan.Choices{Revision: 2, Rules: map[string]dayplan.WeekRule{v.Title: {From: v.Start, Reason: "休日の朝は休む", Limit: 4, Window: "avoid"}}}, Booked: map[string][]string{v.Start: {v.Title}}, Preferences: dayplan.Preferences{Rules: []dayplan.Preference{{Title: v.Title, Start: "2032-03-23", End: "2032-03-24", Mode: dayplan.Pause}}}}
	view, e := basis.Propose(v, func(string) map[string]int64 { return map[string]int64{"本": 7} })
	if e != nil || view.Advice == nil || view.Advice.Paused != 2 || view.Advice.Suggested != 2 || view.Advice.Available != 90 || view.Advice.Existing != 1 || view.Advice.Remaining == nil || *view.Advice.Remaining != 7 {
		t.Fatal(view, e)
	}
	in := ChoiceInput{Input: v, Revision: 2, Action: "accept", Count: 2, Reason: "今回のみ"}
	if _, e := in.Decide(view); e != ErrChoiceChanged {
		t.Fatal(e)
	}
	in.Digest = "fixture"
	view.Digest = in.Digest
	if c, e := in.Decide(view); e != nil || c.Shared != nil || c.Reason != in.Reason {
		t.Fatal(c, e)
	}
	in.Count = 3
	if _, e := in.Decide(view); e != dayplan.ErrPlan {
		t.Fatal(e)
	}
	missing, e := basis.Propose(v, func(string) map[string]int64 { return nil })
	if e != nil || missing.Advice.Missing == "" || missing.Advice.Maximum != 0 {
		t.Fatal(missing, e)
	}
}
