package domain

import (
	"math"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestDailyAmount(t *testing.T) {
	w := Window{Start: "2032-02-29", End: "2032-03-01"}
	b := Budget{Mode: "daily", Start: "2032-02-15", End: w.End, Spent: 7}
	const high = (math.MaxInt64 - 7) / 2
	if d, n, e := w.DailyLimit(b, high); e != nil || d != 2 || n != math.MaxInt64 {
		t.Fatal(d, n, e)
	}
	for _, r := range []int64{-1, high + 1, math.MaxInt64} {
		if _, _, e := w.DailyLimit(b, r); e != ErrChange {
			t.Fatal(r, e)
		}
	}
	if _, e := b.RemainingLimit(math.MaxInt64 - 6); e != ErrChange {
		t.Fatal(e)
	}
	w.Start = w.End
	if d, n, e := w.DailyLimit(b, 5); e != nil || d != 1 || n != 12 {
		t.Fatal(d, n, e)
	}
	w.Start = "2032-03-02"
	if _, _, e := w.DailyLimit(b, 5); e != ErrChange {
		t.Fatal(e)
	}
}

func TestOffsetBudget(t *testing.T) {
	w := Window{Start: "2032-02-29", End: "2032-03-01"}
	days := []forecast.Day{{Date: w.Start, Additional: 13}, {Date: w.End, Additional: 10}}
	daily := Budget{Mode: "daily", Start: "2032-02-15", End: w.End}
	b := Budget{Mode: "dated", Start: daily.Start, End: w.End, Payment: w.End, Limit: 18, Spent: 12}
	for _, tc := range []struct{ spent, want int64 }{{0, 10}, {12, 6}, {20, 0}} {
		b.Spent = tc.spent
		if o, e := w.OffsetBudget(daily, b, days, 23); e != nil || o.BeforePayment != 13 || o.Reduction != tc.want {
			t.Fatal(o, e)
		}
	}
	if _, e := w.OffsetBudget(daily, b, days, 12); e != ErrChange {
		t.Fatal(e)
	}
	b.Payment = b.Start
	if _, e := w.OffsetBudget(daily, b, days, 23); e != ErrChange {
		t.Fatal(e)
	}
	w.Rebased = true
	b.Spent = 0
	if o, e := w.OffsetBudget(daily, b, days, 23); e != nil || o.Payment != w.Start || o.BeforePayment != 0 || o.Reduction != 18 {
		t.Fatal(o, e)
	}
}
