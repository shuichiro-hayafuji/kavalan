//go:build darwin || linux

package msgraph

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"testing"
)

func TestChoices(t *testing.T) {
	q, _ := fixture(t, Event)
	v := dayplan.WeekInput{Start: "2032-03-22", Title: "読書", Desired: 3, Minutes: 30, Free: 90, WeekendMorning: 60}
	advise := func() dayplan.WeekAdvice {
		c, e := q.Choices()
		if e != nil {
			t.Fatal(e)
		}
		a, e := v.Recommend(dayplan.Preferences{}, c, nil, nil)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	save := func(revision int, c dayplan.WeekChoice) error {
		return q.WeekDecision("fixture", func(state WeekState) (*dayplan.WeekChoice, error) {
			if state.Choices.Revision != revision {
				return nil, ErrConflict
			}
			return &c, nil
		})
	}
	choice := dayplan.WeekChoice{Advice: advise(), Action: "skip", Reason: "今回の事情"}
	if save(0, choice) != nil || save(1, choice) != nil || advise().Rule != nil {
		t.Fatal("implicit preference")
	}
	choice.Shared = &dayplan.WeekRule{From: v.Start, Window: "avoid", Reason: choice.Reason, Limit: 3}
	if save(2, choice) != nil || save(2, choice) != ErrConflict {
		t.Fatal("conflict")
	}
	restored, e := OpenQueue(q.dir)
	if e != nil {
		t.Fatal(e)
	}
	q = restored
	if advise().Suggested != 1 {
		t.Fatal("restore")
	}
	rule := *choice.Shared
	rule.Window = "only"
	rule.Reason = "訂正"
	if q.UpdateWeekRule(3, v.Title, &rule) != nil || advise().Suggested != 2 {
		t.Fatal("correction")
	}
	c, _ := q.Choices()
	if c.Records[2].Shared.Window != "avoid" || c.Rules[v.Title].Reason != "訂正" {
		t.Fatal("retroactive")
	}
	if q.UpdateWeekRule(4, v.Title, nil) != nil || advise().Suggested != 3 {
		t.Fatal("reset")
	}
	if r, e := q.Reports(); e != nil || len(r) != 0 {
		t.Fatal("external effect")
	}
}

func TestWeekDecisionUsesRecordedPlan(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	p, _, e := d.prepare()
	if e != nil {
		t.Fatal(e)
	}
	if e = q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest); e != nil {
		t.Fatal(e)
	}
	if e = q.WeekDecision("fixture", func(state WeekState) (*dayplan.WeekChoice, error) {
		ids, titles := state.Digests[p.Date], state.Booked[p.Date]
		if len(ids) != 1 || ids[0] != p.Digest || len(titles) != 1 || titles[0] != p.Review.Events[0].Title {
			t.Fatal("recorded plan")
		}
		return nil, nil
	}); e != nil {
		t.Fatal(e)
	}
}
