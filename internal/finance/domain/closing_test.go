package domain

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestLeapDayClosings(t *testing.T) {
	w := Window{Start: "2032-02-29", End: "2032-03-01", Anchor: 1}
	n := int64(8)
	var entries []Entry
	for _, f := range []Fact{{"first", "給与", w.Start, &n, "confirmed"}, {"second", "給与", w.End, &n, "estimated"}, {"third", "給与", w.End, &n, "confirmed"}} {
		entries = append(entries, Entry{Fact: f})
	}
	required := []forecast.Day{{Date: w.Start, Closing: 6}, {Date: w.End, DebitFirstGap: 1}}
	planned := []forecast.Day{{Date: w.Start, Closing: 2}, {Date: w.End, DebitFirstGap: 5}}
	c, err := w.Closings(entries, nil, required, planned)
	want := MonthEnd{w.Start, 6, 2}
	if err != nil || len(c.MonthEnds) != 1 || len(c.PeriodEnds) != 1 || len(c.BeforePaydays) != 1 || c.MonthEnds[0] != want || c.PeriodEnds[0] != want || c.BeforePaydays[0] != (BeforePayday{want, w.End, "estimated", 1, 5}) {
		t.Fatal(c)
	}
	if _, err = w.Closings(entries, nil, required, planned[:1]); err == nil {
		t.Fatal("日数の不一致")
	}
	planned[0].Date = w.End
	if _, err = w.Closings(entries, nil, required, planned); err == nil {
		t.Fatal("日付の不一致")
	}
}
