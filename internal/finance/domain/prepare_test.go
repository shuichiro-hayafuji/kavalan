package domain

import "testing"

func TestPrepareBudgetWithoutMutation(t *testing.T) {
	old := Budget{ID: "b", Category: "既存", Start: "2032-02-15", End: "2032-03-14", Limit: 12, Spent: 5, Mode: "hold"}
	w := BudgetWindow{Start: old.Start, End: old.End, Anchor: 15, Budgets: []Budget{old}}
	d, e := old.HoldDifference(w.Start, w.End, "daily", "", false)
	if e != nil {
		t.Fatal(e)
	}
	n := int64(9)
	a, e := w.NewDifference("a", NewBudgetRow{Category: "新規", Start: w.Start, Mode: "rate", Yen: &n})
	if e != nil {
		t.Fatal(e)
	}
	idFor := func(NewBudgetRow) string { return "a" }
	trial, e := w.Prepare([]Difference{a}, idFor)
	if e != nil || len(trial) != 2 || trial[1].Mode != "daily" || trial[1].Limit != 0 || !ApplyRevisions(trial, []BudgetRevision{{ID: "a", After: 261}}) {
		t.Fatal(trial, e)
	}
	low := d
	low.After = 4
	low.Delta = -8
	stale := d
	wrong := *d.Hold
	wrong.Remaining++
	stale.Hold = &wrong
	invalid := a
	invalid.After++
	for _, rows := range [][]Difference{{a, a}, {d, a}, {a, d}, {low}, {stale}, {invalid}} {
		if out, e := w.Prepare(rows, idFor); e == nil || out != nil {
			t.Fatal("accepted", rows)
		}
	}
	planned, e := w.Prepare([]Difference{d}, idFor)
	if e != nil || planned[0].Mode != "daily" || w.Budgets[0] != old {
		t.Fatal("mutated", e)
	}
}
