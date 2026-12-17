package consult

import (
	"reflect"
	"testing"
	"time"
)

func TestSemiannualReview(t *testing.T) {
	s := Snapshot{Version: "demo", Start: "2032-03-15", End: "2033-03-14", Anchor: 15, Opening: 180}
	p, z := privateDir(t), privateDir(t)
	b, e := OpenLocalBook(p, z, s)
	if e != nil {
		t.Fatal(e)
	}
	in := MonthlyInput{s.Version, historyHeader + `bank,A,1,2031-12-22,口座振替,10
bank,A,2,2032-01-22,口座振替,50
bank,A,3,2032-02-22,口座振替,10
`}
	a, e := s.Monthly(in)
	if e != nil || len(a.Candidates) != 1 {
		t.Fatal(a, e)
	}
	c := a.Candidates[0]
	if !reflect.DeepEqual(c.Hint, &SemiannualHint{Month: 1, Count: 1, Regular: 10, Total: 50}) {
		t.Fatal(c)
	}
	d := MonthlyChoice{Key: c.Key, Choice: "continue", Category: c.Merchant, First: c.First, Amount: 10, Distinct: true}
	review := func(d MonthlyChoice) (ScheduleReview, error) {
		return b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{d}})
	}
	if _, e := review(d); e == nil {
		t.Fatal("増額の有無が未確認")
	}
	d.Pattern = "fixed"
	fixed, e := review(d)
	if e != nil || fixed.After.Forecast.Days[364].Closing != 60 {
		t.Fatal(e)
	}
	b.Discard(fixed.ID)
	d.Pattern = "semiannual"
	d.HighTotal = 50
	d.HighMonth = 1
	for _, change := range []func(*MonthlyChoice){
		func(x *MonthlyChoice) { x.HighMonth = 7 }, func(x *MonthlyChoice) { x.HighMonth = 0 },
		func(x *MonthlyChoice) { x.HighTotal = 10 }, func(x *MonthlyChoice) { x.HighTotal = 1000000000 },
		func(x *MonthlyChoice) {
			x.Parts = []MonthlyPart{{Category: "甲", Amount: 4}, {Category: "乙", Amount: 6}}
		},
		func(x *MonthlyChoice) { x.Pattern = "fixed" },
	} {
		bad := d
		change(&bad)
		if _, e := review(bad); e == nil {
			t.Fatal(bad)
		}
	}
	r, e := review(d)
	if e != nil || len(r.Schedule.Lines) != 12 || len(b.Snapshot().Schedule.Rules) > 0 {
		t.Fatal(e)
	}
	for i, l := range r.Schedule.Lines {
		want := int64(-10)
		if i == 4 || i == 10 {
			want = -50
		}
		if l.Yen != want || l.Payment != l.Use {
			t.Fatal(l)
		}
	}
	if r.After.Forecast.Days[364].Closing != -20 {
		t.Fatal("通常月との二重計上")
	}
	token := ConfirmImport{r.ID, r.Version, "seasonal"}
	if _, e = b.Import(token); e != nil {
		t.Fatal(e)
	}
	restored, e := OpenLocalBook(p, z, s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = restored.Import(token); e != nil {
		t.Fatal(e)
	}
	rules := restored.Snapshot().Schedule.Rules
	if len(rules) != 1 || rules[0].Yen != -10 || !reflect.DeepEqual(rules[0].ByMonth, map[time.Month]int64{1: -50, 7: -50}) {
		t.Fatal(rules)
	}
}

func TestSemiannualCalendar(t *testing.T) {
	var history []Observation
	for i := 0; i < 9; i++ {
		n := int64(9)
		if i == 1 || i == 7 {
			n = 40
		}
		history = append(history, Observation{Date: time.Date(2031, time.Month(11+i), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Amount: n})
	}
	if h := semiannualHint(history); h == nil || h.Month != 6 || h.Count != 2 {
		t.Fatal(h)
	}
	history[1].Amount = 9
	if h := semiannualHint(history); h != nil {
		t.Fatal(h)
	}
	s := Snapshot{Version: "v", Start: "2032-12-01", End: "2033-02-28", Anchor: 15}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	in := MonthlyInput{s.Version, historyHeader + "card,A,1,2032-10-20,会費,12\ncard,A,2,2032-11-20,会費,12\n"}
	a, e := s.Monthly(in)
	if e != nil || len(a.Candidates) != 1 {
		t.Fatal(e)
	}
	c := a.Candidates[0]
	d := MonthlyChoice{Key: c.Key, Choice: "continue", Category: c.Merchant, First: c.First, Amount: 12, Pattern: "semiannual", HighMonth: 6, HighTotal: 32, MonthsLater: 1, PaymentDay: 12}
	r, e := b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{d}})
	if e != nil || len(r.Schedule.Lines) < 2 || r.Schedule.Lines[0].Payment != "2033-01-12" || r.Schedule.Lines[0].Yen != -32 || r.Schedule.Lines[1].Yen != -12 || r.After.Forecast.Days[30].Closing != 0 || r.After.Forecast.Days[42].Closing != -32 {
		t.Fatal(e, r.Schedule)
	}
}
