package consult

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func pairSample() Snapshot {
	return Snapshot{
		Version: "sample", Anchor: 15, Start: "2031-12-15", End: "2032-03-14", ForecastStart: "2031-12-30",
		Budgets: []Budget{
			{ID: "one", Category: "食費", Start: "2031-12-15", End: "2032-01-14", Limit: 100, Spent: 120},
			{ID: "two", Category: "食費", Start: "2032-01-15", End: "2032-02-14", Limit: 90, Spent: 10},
			{ID: "three", Category: "食費", Start: "2032-02-15", End: "2032-03-14", Limit: 200},
			{ID: "other", Category: "交際費", Start: "2031-12-15", End: "2032-01-14", Limit: 300}},
		Policies: map[string]string{"one": "今期", "two": "翌期", "three": "秘密の翌々期", "other": "秘密の別費目"},
		PolicyWindows: []PolicyWindow{
			{Category: "食費", Start: "2031-12-18", End: "2031-12-29", Text: "秘密の過去"},
			{Category: "食費", Start: "2032-01-14", End: "2032-01-15", Pause: true}},
	}
}

func TestBudgetPairScope(t *testing.T) {
	s := pairSample()
	original := clone(s)
	q := Query{"budget_pair", s.since(), s.since(), "食費"}
	r, e := s.Select(q)
	if e != nil || r.Start != q.Start || r.End != "2032-02-14" || r.BudgetPair == nil {
		t.Fatal(e, r)
	}
	p := r.BudgetPair
	if p.Missing != "" || p.Current.Remaining != -20 || p.Next.Remaining != 80 || *p.Delta != (BudgetTotals{-10, -110, 100}) {
		t.Fatal(p)
	}
	if len(p.Current.Policies) != 2 || len(p.Next.Policies) != 2 || p.Current.Policies[0].Start != s.since() || !p.Current.Policies[1].Pause || !p.Next.Policies[0].Pause || p.Next.Policies[1].Text != "翌期" {
		t.Fatal(p)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "秘密") || !reflect.DeepEqual(s, original) {
		t.Fatal("scope or mutation")
	}
	if source := selectionSource(q, r); source.Scope != "食費 ・ 2031-12-30〜2032-02-14" {
		t.Fatal(source)
	}
	for _, bad := range []Query{
		{"budget_pair", s.Start, s.Start, "食費"},
		{"budget_pair", s.since(), s.End, "食費"},
		{"budget_pair", s.since(), s.since(), " "},
	} {
		if _, e := s.Select(bad); e == nil {
			t.Fatal(bad)
		}
	}
}
func TestBudgetPairPartial(t *testing.T) {
	s := pairSample()
	q := Query{"budget_pair", s.since(), s.since(), "交際費"}
	for _, category := range []string{"交際費", "他", "食費"} {
		q.Category = category
		if category == "食費" {
			s.End = "2032-01-14"
		}
		r, e := s.Select(q)
		if e != nil || r.BudgetPair == nil || r.BudgetPair.Next != nil || r.BudgetPair.Delta != nil || r.BudgetPair.Missing == "" || (r.BudgetPair.Current == nil) != (category == "他") {
			t.Fatal(r, e)
		}
	}
	s = pairSample()
	s.Budgets[1].Limit = math.MaxInt64
	if _, e := s.Select(q); e == nil {
		t.Fatal("overflow")
	}
	s = pairSample()
	s.Budgets[1].Start = "2032-01-13"
	if _, e := s.Select(q); e == nil {
		t.Fatal("overlap")
	}
}
