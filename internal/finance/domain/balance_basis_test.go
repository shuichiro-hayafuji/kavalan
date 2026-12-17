package domain

import "testing"

func TestBalanceThrough(t *testing.T) {
	window := Window{Start: "2032-02-01", End: "2032-02-29"}
	income, expense := int64(1), int64(-1)
	row := func(date string, amount *int64) Entry {
		return Entry{Fact: Fact{Date: date, Yen: amount, Confidence: "estimated"}}
	}
	in := row("2032-02-01", &income)
	out := row("2032-02-15", &expense)
	included, linked := in, out
	included.Included = true
	linked.Linked = true
	unknown := Entry{Fact: Fact{Confidence: "unknown"}}
	entries := []Entry{in, out, included, linked, unknown, row("2032-01-31", &income), row("2032-02-16", &expense)}
	budgets := []Budget{{ID: "a", Start: "2032-02-15"}, {ID: "b", Start: "2032-02-16"}}
	basis := window.BalanceThrough("2032-02-15", entries, budgets, map[string]int64{"a": 5, "b": 2}, 3)
	if basis.EstimatedIncome != 1 || basis.EstimatedExpense != 1 || basis.Unknown != 1 || basis.UnknownBreakdown.MissingAmount != 1 || basis.UnknownBreakdown.Undated != 1 || basis.BudgetGaps != 3 || basis.UndatedBudgets != 1 || !basis.Provisional() {
		t.Fatal(basis)
	}
	if missing := window.BalanceThrough("", entries, budgets, nil, 3); missing != (BalanceBasis{}) || !missing.Provisional() {
		t.Fatal(missing)
	}
	if confirmed := window.BalanceThrough(window.End, nil, nil, nil, 0); confirmed.Provisional() {
		t.Fatal(confirmed)
	}
}
