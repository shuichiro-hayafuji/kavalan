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
		Facts:    []Fact{{ID: "pay", Category: "給与", Date: "2032-02-15", Yen: yen(30), Confidence: "estimated"}},
		Budgets:  []Budget{{"food", "食費", "2032-02-13", "2032-02-14", 10, 0, "dated", "2032-02-16"}, {"next", "食費", "2032-02-15", "2032-02-18", 12, 0, "daily", ""}},
		Policies: map[string]string{"food": "外食は控える", "next": "昼食を優先"}}
	initial := clone(s)
	q := Shopping{"v", "food", s.Start, s.Start, 8}
	r, e := s.Assess(q)
	if e != nil || r.Remaining != 10 || r.After != 2 || r.Gap != 3 || r.PaymentBalance != -3 || r.FirstGap != s.Start || r.Policy != "外食は控える" || r.Later == nil || r.Later.Date != "2032-02-16" || r.Later.Remaining != 1 || r.Later.Confidence != "estimated" || r.Later.Policy != "昼食を優先" || r.Later.PriorGap != 0 {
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
		r, e := b.ReviewFacts(Intake{Version: v, Policy: &PolicyChange{BudgetID: "s", Text: text}})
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
	if _, e = b.ReviewFacts(Intake{Version: b.Snapshot().Version, Policy: &PolicyChange{BudgetID: "s", Text: strings.Repeat("本", 501)}}); !errors.Is(e, ErrCandidate) {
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

func TestFutureDailyPurchase(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-03-15", End: "2032-03-18", Opening: 5,
		Budgets: []Budget{{ID: "food", Category: "食費", Start: "2032-03-15", End: "2032-03-17", Limit: 12, Spent: 2, Mode: "daily"}}}
	initial := clone(s)
	// 残り10円を4、3、3円に配分。最終日の買い物では先の7円を使わない。
	for _, amount := range []int64{2, 3, 5} {
		a, e := s.Assess(Shopping{"v", "food", "2032-03-17", "2032-03-18", amount})
		if e != nil || a.DailyBeforeUse != 7 || a.PriorGap != 2 || a.Remaining != 3 || a.After != 3-amount || a.BeforePaymentBalance != -5 || a.PaymentBalance != -5-max(0, amount-3) || !reflect.DeepEqual(initial, s) {
			t.Fatal(amount, a, e)
		}
	}
	s.ForecastStart = "2032-03-16"
	s.AsOf = "2032-03-16T00:00:00+09:00"
	s.BalanceSource = "test"
	a, e := s.Assess(Shopping{"v", "food", "2032-03-17", "2032-03-17", 5})
	if e != nil || a.DailyBeforeUse != 5 || a.Remaining != 5 || a.PaymentBalance != -5 {
		t.Fatal(a, e)
	}
}

func TestBudgetRefDayAndScope(t *testing.T) {
	s := fixture()
	s.Policies = map[string]string{"s": "private"}
	if _, e := s.Select(Query{"budget_refs", s.Start, s.End, "social"}); e == nil {
		t.Fatal("multiple days")
	}
	for _, tc := range []struct {
		day, category string
		count         int
	}{
		{s.Start, "social", 1}, {s.Start, "", 2}, {s.End, "social", 0}, {s.Start, "soc", 0},
	} {
		r, e := s.Select(Query{"budget_refs", tc.day, tc.day, tc.category})
		if e != nil || len(r.Refs) != tc.count || len(r.Budgets)+len(r.Policies)+len(r.Facts)+len(r.Remaining) != 0 {
			t.Fatal(tc, r, e)
		}
	}
}

func TestDelayProtectsPriorDailyBudget(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-03-15", End: "2032-03-18", Opening: 0,
		Budgets: []Budget{{ID: "food", Category: "食費", Start: "2032-03-15", End: "2032-03-18", Limit: 40, Mode: "daily"}},
		Facts:   []Fact{{ID: "pay", Category: "給与", Date: "2032-03-17", Yen: yen(100), Confidence: "confirmed"}}}
	// 給与の翌日は最終日。先に3日分を確保すると10円だけ残る。
	for _, n := range []int64{10, 11} {
		a, e := s.Assess(Shopping{"v", "food", s.Start, s.Start, n})
		if e != nil || (a.Later != nil) != (n == 10) {
			t.Fatal(n, a, e)
		}
		if a.Later != nil && (a.Later.Remaining != 0 || a.Later.PriorGap != 20) {
			t.Fatal(a.Later)
		}
	}
}

func TestPolicyWindowRestore(t *testing.T) {
	dir := privateDir(t)
	b := openTest(t, privateDir(t), dir)
	set := func(c PolicyChange) { t.Helper(); mealCommit(t, b, Intake{Policy: &c}) }
	set(PolicyChange{BudgetID: "f", Scope: "default", Text: "食事を優先"})
	set(PolicyChange{BudgetID: "f", Text: "外食は控える"})
	w := PolicyChange{BudgetID: "f", Scope: "window", Start: "2032-02-14", End: "2032-02-15", Pause: true}
	set(w)
	b = openTest(t, privateDir(t), dir)
	before := b.Snapshot()
	check := func(day, note string, paused bool) {
		t.Helper()
		s := b.Snapshot()
		result, e := s.Select(Query{"policies", day, day, "food"})
		if e != nil || result.Policies["f"] != note || strings.Contains(result.PolicyScopes["f"], "休止") != paused {
			t.Fatal(day, result, e)
		}
		a, e := s.Assess(Shopping{s.Version, "f", day, s.End, 1})
		if e != nil || a.Policy != note || a.PolicyScope != result.PolicyScopes["f"] {
			t.Fatal(day, a, e)
		}
	}
	check(before.Start, "外食は控える", false)
	check(w.Start, "", true)
	check(w.End, "", true)
	check(before.End, "外食は控える", false)
	for _, bad := range []PolicyChange{
		{BudgetID: "f", Scope: "window", Start: w.End, End: before.End, Text: "重複"},
		{BudgetID: "f", Scope: "window", Start: w.Start, End: w.End, Text: "同時", Pause: true},
		{BudgetID: "s", Scope: "window", Start: w.End, End: before.End, Pause: true},
		{BudgetID: "f", Scope: "window", Start: w.End, End: w.Start, Pause: true},
		{BudgetID: "f", Scope: "default", Pause: true},
		{BudgetID: "f", Scope: "other", Text: "invalid"},
	} {
		if _, e := b.ReviewFacts(Intake{Version: before.Version, Policy: &bad}); !errors.Is(e, ErrCandidate) || !reflect.DeepEqual(before, b.Snapshot()) {
			t.Fatal(bad, e)
		}
	}
	w.Pause = false
	w.Text = "旅行中"
	set(w)
	check(w.End, "旅行中", false)
	w.Text = ""
	set(w)
	check(w.End, "外食は控える", false)
	set(PolicyChange{BudgetID: "f"})
	check(w.End, "食事を優先", false)
	set(PolicyChange{BudgetID: "f", Scope: "default"})
	check(w.End, "", false)
}
