package consult

import "testing"

func TestActivityBalances(t *testing.T) {
	b := Book{state: Snapshot{Start: "2032-01-15", ForecastStart: "2032-01-20", End: "2032-03-14", Budgets: []Budget{
		{Category: "A", Start: "2032-01-15", End: "2032-02-14", Limit: 100, Spent: 30},
		{Category: "A", Start: "2032-02-15", End: "2032-03-14", Limit: 200, Spent: 210},
	}}}
	if b.ActivityBudgets("2032-01-19") != nil || b.ActivityBudgets("2032-02-14")["A"] != 70 || b.ActivityBudgets("2032-02-15")["A"] != -10 || b.ActivityBudgets("2032-03-15") != nil {
		t.Fatal("period")
	}
	b.state.Budgets = append(b.state.Budgets, b.state.Budgets[0])
	if len(b.ActivityBudgets("2032-02-14")) != 0 {
		t.Fatal("ambiguous")
	}
}
