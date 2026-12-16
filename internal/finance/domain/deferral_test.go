package domain

import (
	"math"
	"testing"
)

func TestBudgetDeferral(t *testing.T) {
	b := Budget{ID: "home", Category: "fixture", Start: "2032-01-01", End: "2032-01-31", Limit: 10, Spent: 2, Mode: "daily"}
	w := Window{Start: "2032-01-01", End: "2032-02-29"}
	m := Deferral{b.ID, w.End, 8, 1}
	plan, e := w.DeferBudget([]Budget{b}, []Deferral{m})
	if e != nil || len(plan.Debits) != 1 || plan.Debits[0].Date != w.End || *plan.Debits[0].Yen != -9 || !plan.Debits[0].Budget || *plan.Changes[0].Limit != 2 || plan.Categories[b.ID] != b.Category {
		t.Fatal(plan, e)
	}
	for _, moves := range [][]Deferral{{m, m}, {{b.ID, b.End, 1, 0}}, {{b.ID, "2032-03-01", 1, 0}}, {{b.ID, w.End, 9, 0}}, {{b.ID, w.End, 1, math.MaxInt64}}, {{"other", w.End, 1, 0}}} {
		got, e := w.DeferBudget([]Budget{b}, moves)
		if e != ErrChange || got.Debits != nil || got.Changes != nil || got.Categories != nil {
			t.Fatal(got, e)
		}
	}
	w.Start, w.Rebased = "2032-01-15", true
	b.Mode, b.Payment = "dated", "2032-01-03"
	for _, date := range []string{"2032-01-15", "2032-01-16"} {
		m.Payment = date
		_, e = w.DeferBudget([]Budget{b}, []Deferral{m})
		if (date == w.Start) != (e == ErrChange) {
			t.Fatal(date, e)
		}
	}
}
