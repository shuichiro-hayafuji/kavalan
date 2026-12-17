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

func TestPolicyPeriodAt(t *testing.T) {
	w := Window{Start: "2032-02-28", End: "2032-03-01"}
	budgets := []Budget{{ID: "a", Category: "食費", Start: "2032-02-15", End: "2032-03-14"}}
	for _, note := range []string{"", "今期"} {
		p := Policies{Period: map[string]string{"a": note}, Windows: []PolicyWindow{{Category: "食費", Start: "2032-02-29", End: "2032-02-29", Pause: true}}}
		b, spans, e := p.PeriodAt(w, budgets, "食費", "2032-02-29")
		if e != nil || b == nil || b.ID != "a" || len(spans) != 3 {
			t.Fatal(b, spans, e)
		}
		for i, day := range []string{w.Start, "2032-02-29", w.End} {
			want := PolicySpan{Start: day, End: day, Text: note}
			if i == 1 {
				want.Pause = true
				want.Text = ""
			}
			if spans[i] != want {
				t.Fatal(spans)
			}
		}
		if _, _, err := p.PeriodAt(w, append(budgets, budgets[0]), "食費", w.Start); err != ErrPolicy {
			t.Fatal("ambiguous")
		}
		if _, _, err := p.PeriodAt(w, budgets, "食費", "2032-02-27"); err != ErrPolicy {
			t.Fatal("past")
		}
	}
}
