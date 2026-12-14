package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAdviceCashflow(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-02-13", End: "2032-02-18", Opening: 5,
		Facts:    []Fact{{"pay", "給与", "2032-02-15", yen(30), "estimated"}},
		Budgets:  []Budget{{"food", "食費", "2032-02-13", "2032-02-14", 10, 0, "dated", "2032-02-16"}, {"next", "食費", "2032-02-15", "2032-02-18", 12, 0, "daily", ""}},
		Policies: map[string]string{"food": "外食は控える", "next": "昼食を優先"}}
	initial := clone(s)
	q := Shopping{"v", "food", s.Start, s.Start, 8}
	r, e := s.Assess(q)
	if e != nil || r.Remaining != 10 || r.After != 2 || r.Gap != 3 || r.PaymentBalance != -3 || r.FirstGap != s.Start || r.Policy != "外食は控える" || r.Later == nil || r.Later.Date != "2032-02-16" || r.Later.Remaining != 4 || r.Later.Confidence != "estimated" || r.Later.Policy != "昼食を優先" || r.Later.PriorGap != 0 {
		t.Fatal(r, e)
	}
	q.Payment = "2032-02-15"
	r, e = s.Assess(q)
	if e != nil || r.Later != nil || r.DebitFirstGap == 0 || r.PaymentBalance < 0 || r.BeforePaymentBalance-r.PaymentBalance != 8 {
		t.Fatal(r, e)
	}
	q.Payment = s.Start
	q.Amount = 13
	r, e = s.Assess(q)
	if e != nil || r.After != -3 || r.Later != nil || !reflect.DeepEqual(initial, s) {
		t.Fatal(r, e)
	}
	q.Version = "old"
	if _, e = s.Assess(q); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	q.Version = "v"
	q.Payment = "2032-02-12"
	if _, e = s.Assess(q); !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
}

func TestPolicyRestoreScope(t *testing.T) {
	dir := privateDir(t)
	b := openTest(t, privateDir(t), dir)
	set := func(text string) {
		t.Helper()
		v := b.Snapshot().Version
		r, e := b.ReviewFacts(Intake{Version: v, Policy: &PolicyChange{"s", text}})
		if e != nil || r.AfterPolicy != text || r.BeforePolicy != b.Snapshot().Policies["s"] || r.ID == "" {
			t.Fatal("review", e)
		}
		if _, e = b.Import(ConfirmImport{r.ID, v, v}); e != nil {
			t.Fatal(e)
		}
	}
	set("映画は控える")
	set("本は控える")
	b = openTest(t, privateDir(t), dir)
	s := b.Snapshot()
	if s.Policies["s"] != "本は控える" {
		t.Fatal("restore")
	}
	s.Policies["s"] = "他の方針"
	if b.Snapshot().Policies["s"] != "本は控える" {
		t.Fatal("shared map")
	}
	r, e := s.Assess(Shopping{s.Version, "f", s.Start, s.Start, 1})
	if e != nil || r.Policy != "" {
		t.Fatal("scope", e)
	}
	set("")
	if len(b.Snapshot().Policies) != 0 {
		t.Fatal("clear")
	}
	if _, e = b.ReviewFacts(Intake{Version: b.Snapshot().Version, Policy: &PolicyChange{"s", strings.Repeat("本", 501)}}); !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
}
func TestShoppingIsReadOnly(t *testing.T) {
	s := fixture()
	orig := clone(s)
	r, e := s.Discuss(context.Background(), "購入", func(_ context.Context, in Turn) (string, error) {
		if len(in.History) == 0 {
			return `{"Shopping":{"Version":"v1","Use":"2032-02-13","Payment":"2032-02-15","BudgetID":"f","Amount":10}}`, nil
		}
		return `{"Answer":"試算しました"}`, nil
	})
	if e != nil || len(r.Advice) != 1 || len(r.Proposals) != 0 || !reflect.DeepEqual(s, orig) {
		t.Fatal(e)
	}
	if _, e = parseStep(`{"Shopping":{},"Answer":"二重"}`); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
}

func TestPolicySelection(t *testing.T) {
	s := Snapshot{Start: "2032-02-01", End: "2032-03-31", Budgets: []Budget{
		{ID: "a", Category: "x", Start: "2032-02-01", End: "2032-02-29", Limit: 8, Spent: 6},
		{ID: "b", Category: "y", Start: "2032-02-01", End: "2032-02-29"},
		{ID: "c", Category: "x", Start: "2032-03-01", End: "2032-03-31"},
	}, Policies: map[string]string{"a": "対象", "b": "他費目", "c": "他期間"}}
	for _, kind := range []string{"facts", "budgets"} {
		r, e := s.Select(Query{kind, s.Start, s.End, ""})
		if e != nil || r.Policies != nil || r.Remaining != nil {
			t.Fatal(r, e)
		}
	}
	for _, q := range []Query{{"policies", s.Start, s.Start, ""}, {"policies", s.Start, s.End, "x"}} {
		if _, e := s.Select(q); e == nil {
			t.Fatal(q)
		}
	}
	r, e := s.Select(Query{"policies", s.Start, s.Start, "x"})
	if e != nil || len(r.Policies) != 1 || r.Policies["a"] != "対象" || len(r.Budgets) != 1 || len(r.Remaining) != 1 || r.Remaining["a"] != 2 {
		t.Fatal(r, e)
	}
}
