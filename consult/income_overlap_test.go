package consult

import (
	"errors"
	"reflect"
	"testing"
)

func TestIncomeOverlapChoices(t *testing.T) {
	one, two := int64(820), int64(800)
	s := Snapshot{Version: "v1", Start: "2032-04-01", End: "2032-06-30", Anchor: 1, Opening: 100, Facts: []Fact{
		{ID: "a", Category: "給与", Date: "2032-04-15", Yen: &one, Confidence: "estimated"},
		{ID: "b", Category: "給与", Date: "2032-05-15", Yen: &two, Confidence: "confirmed"},
		{ID: "c", Category: "手当", Date: "2032-06-15", Yen: &one, Confidence: "estimated"},
	}}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	in := ScheduleInput{Version: "v1", Rules: []Series{{ID: "work/first", Category: "給与", First: "2032-04-15", Every: 1, Yen: 820, Exceptions: map[string]Adjustment{}}}}
	r, e := b.ReviewSchedule(in)
	if e != nil || r.ID != "" || len(r.IncomeOverlaps) != 2 || !reflect.DeepEqual(r.Before, r.After) {
		t.Fatal(e, r.ID, r.IncomeOverlaps)
	}
	a, c := r.IncomeOverlaps[0], r.IncomeOverlaps[1]
	if a.Month != "2032-04" || a.Existing[0].Confirmed || !c.Existing[0].Confirmed || c.Existing[0].Yen != 800 || !a.CanSkip {
		t.Fatal(a, c)
	}
	in.IncomeChoices = map[string]string{a.Token: "skip"}
	if p, e := b.ReviewSchedule(in); e != nil || p.ID != "" || len(p.IncomeOverlaps) != 2 {
		t.Fatal(e, p.ID)
	}
	in.IncomeChoices[c.Token] = "invalid"
	if _, e = b.ReviewSchedule(in); !errors.Is(e, ErrSchedule) {
		t.Fatal(e)
	}
	in.IncomeChoices[c.Token] = "distinct"
	in.Rules[0].Yen++
	if _, e = b.ReviewSchedule(in); !errors.Is(e, ErrSchedule) {
		t.Fatal(e)
	}
	in.Rules[0].Yen--
	r, e = b.ReviewSchedule(in)
	if e != nil || r.ID == "" || len(r.Changes) != 2 || r.After.Forecast.Days[90].Closing != 100+820+800+820+2*820 {
		t.Fatal(e, r.ID, r.Changes, r.After.Forecast.Days[90].Closing)
	}
	if len(in.Rules[0].Exceptions) != 0 {
		t.Fatal("request mutated")
	}
	b.Discard(r.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("discard changed ledger")
	}
	r, e = b.ReviewSchedule(in)
	if e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, "income"}); e != nil {
			t.Fatal(e)
		}
	}
	snap := b.Snapshot()
	if len(snap.Facts) != 5 || !snap.Schedule.Rules[0].Exceptions["2032-04"].Skip {
		t.Fatal(snap.Schedule)
	}
	if _, e = b.ReviewSchedule(in); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	rule := snap.Schedule.Rules[0]
	rule.Last = "2032-05-15"
	next, e := b.ReviewSchedule(ScheduleInput{Version: snap.Version, Rules: []Series{rule}})
	if e != nil || next.ID == "" || len(next.IncomeOverlaps) > 0 {
		t.Fatal(e, next.IncomeOverlaps)
	}
	single := ScheduleInput{Version: snap.Version, Single: &SinglePayment{Key: "work/first/2032-05", Payment: "2032-05-15", Amount: 888}}
	p, e := b.ReviewSchedule(single)
	if e != nil || p.ID != "" || len(p.IncomeOverlaps) != 1 || p.IncomeOverlaps[0].CanSkip {
		t.Fatal(e, p.IncomeOverlaps)
	}
	single.IncomeChoices = map[string]string{p.IncomeOverlaps[0].Token: "skip"}
	if _, e = b.ReviewSchedule(single); !errors.Is(e, ErrSchedule) {
		t.Fatal(e)
	}
	single.IncomeChoices[p.IncomeOverlaps[0].Token] = "distinct"
	if v, e := b.ReviewSchedule(single); e != nil || v.ID == "" || v.Single == nil {
		t.Fatal(e, v.ID)
	}
}

func TestIncomeMovedToAnotherMonth(t *testing.T) {
	n := int64(900)
	s := Snapshot{Version: "v1", Start: "2032-04-01", End: "2032-06-30", Anchor: 1, Facts: []Fact{
		{ID: "one", Category: "給与", Date: "2032-05-01", Yen: &n, Confidence: "estimated"},
		{ID: "two", Category: "給与", Date: "2032-05-01", Yen: &n, Confidence: "confirmed"},
		{ID: "csv/example", Category: "給与", Date: "2032-05-15", Yen: &n, Confidence: "confirmed"},
	}}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	in := ScheduleInput{Version: s.Version, Rules: []Series{{ID: "new", Category: "給与", First: "2032-04-15", Every: 1, Yen: n, Exceptions: map[string]Adjustment{"2032-04": {Payment: "2032-05-01"}}}}}
	r, e := b.ReviewSchedule(in)
	if e != nil || len(r.IncomeOverlaps) != 1 || r.IncomeOverlaps[0].Month != "2032-04" || len(r.IncomeOverlaps[0].Existing) != 2 {
		t.Fatal(e, r.IncomeOverlaps)
	}
	in.IncomeChoices = map[string]string{r.IncomeOverlaps[0].Token: "skip"}
	r, e = b.ReviewSchedule(in)
	if e != nil || len(r.Pairs) != 1 || r.ID != "" || r.Pairs[0].Scheduled.ID != "series/new/2032-05" {
		t.Fatal(e, r.Pairs)
	}
	in.Decisions = []Decision{{CSV: "csv/example", Scheduled: "series/new/2032-05", Choice: "same"}}
	r, e = b.ReviewSchedule(in)
	if e != nil || r.ID == "" || len(r.MatchedIncome) != 1 || len(r.Schedule.Lines) != 2 {
		t.Fatal(e, r.MatchedIncome)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "save"}); e != nil {
		t.Fatal(e)
	}
	rule := b.Snapshot().Schedule.Rules[0]
	if !rule.Exceptions["2032-04"].Skip || rule.Exceptions["2032-05"].Skip || in.Rules[0].Exceptions["2032-04"].Payment != "2032-05-01" {
		t.Fatal(rule)
	}
}
