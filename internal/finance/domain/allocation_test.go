package domain

import "testing"

func TestLivingCosts(t *testing.T) {
	w := Window{Start: "2032-02-15", End: "2032-03-14"}
	var rows []Budget
	for _, cat := range []string{"交際費", "食費", "日用品"} {
		rows = append(rows, Budget{ID: cat, Category: cat, Start: w.Start, End: w.End, Mode: "daily"})
	}
	if got, issue := w.LivingCosts(rows, "", "日用品"); issue != nil || got != [3]int{1, 2, 0} {
		t.Fatal(got, issue)
	}
	if got, issue := w.LivingCosts(rows, w.Start, "交際費"); issue != nil || got != [3]int{1, 0, 2} {
		t.Fatal(got, issue)
	}
	if _, issue := w.LivingCosts(rows[:2], "", "日用品"); issue == nil || issue.Reason != ErrMissingBudget {
		t.Fatal(issue)
	}
	if _, issue := w.LivingCosts(append(rows, rows[1]), "", "日用品"); issue == nil || issue.Reason != ErrAmbiguousBudget {
		t.Fatal(issue)
	}
	rows[2].Mode = "dated"
	rows[2].Payment = "2032-02-14"
	if _, issue := w.LivingCosts(rows, "", "日用品"); issue == nil || issue.Reason != ErrChange {
		t.Fatal(issue)
	}
	w.Rebased = true
	if _, issue := w.LivingCosts(rows, "", "日用品"); issue != nil {
		t.Fatal(issue)
	}
}
