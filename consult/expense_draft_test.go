package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestExpenseDraftSelection(t *testing.T) {
	s := expenseSample()
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, firstExpense, lessExpense, `{"Answer":"比較"}`))
	plans := r.ExpensePlans
	if e != nil || len(plans) != 3 || plans[0].Draft != nil || plans[1].Draft == nil || plans[2].Draft == nil || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal(e, r.Text)
	}
	d := plans[2].Draft
	c := d.Row.Candidate
	if d.Version != s.Version || c.Fact.ID == plans[1].Draft.Row.Candidate.Fact.ID || strings.Contains(strings.Join(th.previous, ""), c.Fact.ID) || c.Fact.Date != "2032-04-05" || *c.Fact.Yen != -30000 || c.Fact.Confidence != "estimated" || c.Evidence.Source == "" || c.Distinct || !c.Select {
		t.Fatal(c)
	}
	input := Intake{Version: d.Version, Rows: []Candidate{c}}
	rev, e := b.ReviewFacts(input)
	if e != nil || rev.ID == "" {
		t.Fatal(e)
	}
	b.Discard(rev.ID)
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("破棄後の変更")
	}
	input.Rows[0].Fact.Yen = yen(-24000)
	rev, e = b.ReviewFacts(input)
	if e != nil || rev.ID == "" {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		saved, e := b.Import(ConfirmImport{rev.ID, rev.Version, "commit"})
		if e != nil || saved.Count != 1 {
			t.Fatal(e, saved.Count)
		}
	}
	after := b.Snapshot()
	if !reflect.DeepEqual(after.Facts, append(s.Facts, input.Rows[0].Fact)) || !reflect.DeepEqual(after.Budgets, s.Budgets) {
		t.Fatal(after.Facts)
	}
	if _, e := b.ReviewFacts(input); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestExpenseDraftOverlap(t *testing.T) {
	s := expenseSample()
	var th Thread
	held, e := th.Discuss(t.Context(), s, 0, "4月10日に旅行費15000円払ったら？", nil)
	if e != nil || !held.ExpenseHeld || len(held.ExpensePlans) != 0 {
		t.Fatal(e, held.Text)
	}
	r, e := th.Discuss(t.Context(), s, 1, separateExpense, nil)
	if e != nil || len(r.ExpensePlans) != 2 || r.ExpensePlans[1].Draft == nil {
		t.Fatal(e, r.Text)
	}
	row := r.ExpensePlans[1].Draft.Row
	if row.Candidate.Fact.Category != "旅行費" || row.Status != "review" || len(row.Matches) != 1 || row.Candidate.Distinct {
		t.Fatal(row)
	}
	b, _ := NewBook(s)
	input := Intake{Version: s.Version, Rows: []Candidate{row.Candidate}}
	for _, distinct := range []bool{false, true} {
		input.Rows[0].Distinct = distinct
		rev, e := b.ReviewFacts(input)
		if e != nil || (rev.ID != "") != distinct {
			t.Fatal(e, rev.ID)
		}
	}
}
