package domain

import (
	"math"
	"testing"
)

func TestWeeklySpending(t *testing.T) {
	const start = "2032-02-09"
	const end = "2032-02-15"
	budgets := []Budget{{ID: "a", Start: "2032-01-15", End: "2032-02-14", Limit: 30, Spent: 20}, {ID: "b", Start: end, End: "2032-03-14", Limit: 40, Spent: 5}}
	purchases := []Purchase{{BudgetID: "a", Use: "2032-02-08", Amount: 12, Method: "card"}, {BudgetID: "a", Use: start, Amount: 8, Method: "card"}, {BudgetID: "b", Use: end, Amount: 5, Method: "charge"}}
	for _, detail := range []bool{false, true} {
		got, e := WeeklySpending(start, end, budgets, purchases, detail)
		if e != nil || got.Count != 2 || got.Spent != 13 {
			t.Fatal(got, e)
		}
		if detail {
			if len(got.Budgets) != 2 || got.Budgets[0].WeekSpent != 8 || got.Budgets[0].Remaining != 10 || got.Budgets[1].Remaining != 35 || len(got.Uses) != 2 {
				t.Fatal(got)
			}
		} else if got.Uses != nil || got.Budgets != nil {
			t.Fatal("details")
		}
	}
	if _, e := WeeklySpending(start, end, budgets[:1], purchases, true); e != ErrPurchase {
		t.Fatal("missing budget")
	}
	purchases[1].Amount = math.MaxInt64
	if _, e := WeeklySpending(start, end, budgets, purchases, false); e != ErrPurchase {
		t.Fatal("overflow")
	}
}
