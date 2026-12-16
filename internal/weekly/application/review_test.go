package application

import (
	finance "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
	"testing"
)

func TestReviewWindowAndPrivacy(t *testing.T) {
	r := Records{
		Start: "2032-02-09", End: "2032-02-15",
		Weights:     map[string]int{"2032-02-09": 61000, "2032-02-15": 62000, "2032-02-16": 64000},
		Reflections: map[string]string{"2032-02-09": "メモ"}, Revision: 5,
		Purchases: []finance.Purchase{{ID: "x", BudgetID: "b", Amount: 5, Use: "2032-02-15", Method: "card"}, {ID: "y", Amount: 6, Use: "2032-02-16"}},
		Budgets:   []finance.Budget{{ID: "b", Start: "2032-02-15", End: "2032-03-14", Limit: 8, Spent: 5}},
	}
	for _, detail := range []string{"", "plans", "meals", "weight", "budget"} {
		w, e := r.Review("2032-02-15", detail)
		if e != nil || w.Start != r.Start || w.End != r.End || !w.Covered || w.Average != 61500 || w.Weights != 2 || w.Spent != 5 || w.Count != 1 || w.Revision != 5 || w.Reflection != "メモ" || w.MealDays != 0 {
			t.Fatal(w, e)
		}
		if (len(w.Measurements) > 0) != (detail == "weight") || (len(w.Meals) > 0) != (detail == "meals") || (len(w.Uses) > 0) != (detail == "budget") || (len(w.Budgets) > 0) != (detail == "budget") {
			t.Fatal(w, detail)
		}
	}
	if _, e := r.Review(r.Start, "unknown"); e != ErrReview {
		t.Fatal(e)
	}
}
