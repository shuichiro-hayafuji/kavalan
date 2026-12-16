package domain

import "testing"

func TestPolicyPrecedence(t *testing.T) {
	b := Budget{ID: "a", Category: "food", Start: "2032-02-15", End: "2032-03-14"}
	var p Policies
	for _, c := range []PolicyChange{{BudgetID: "a", Scope: "default", Text: "通常"}, {BudgetID: "a", Text: "今期"}, {BudgetID: "a", Scope: "window", Start: "2032-02-28", End: "2032-02-29", Pause: true}} {
		if _, _, n, err := p.Edit(c, b, b.Start, b.End); err != nil || n != 1 {
			t.Fatal(n, err)
		}
	}
	if d, _ := p.Effective(b, "2032-02-29"); !d.Pause || d.Text != "" {
		t.Fatal(d)
	}
	if d, _ := p.Effective(b, "2032-03-01"); d.Pause || d.Text != "今期" {
		t.Fatal(d)
	}
	if _, _, _, err := p.Edit(PolicyChange{BudgetID: "a", Scope: "inferred", Text: "推定"}, b, b.Start, b.End); err != ErrPolicy {
		t.Fatal(err)
	}
	if p.Period["a"] != "今期" || p.Default["food"] != "通常" {
		t.Fatal(p)
	}
}
