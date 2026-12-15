package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSpendingFollowup(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{{"x", "s", "2032-02-14", "card", "card", "架空品名", 9}}
	s.Budgets[1].Spent = 9
	s.Budgets[1].Category = "日用品"
	s.Budgets[0].Category = "食費"
	old := clone(s)
	var th Thread
	const a = `{"Query":{"Kind":"spending","Start":"2032-02-14","End":"2032-02-14"}}`
	const b = `{"Query":{"Kind":"spending","Start":"2032-02-16","End":"2032-02-16"}}`
	const answer = `{"Answer":"2032-02-13の試算"}`
	initial, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, a, b, a, answer))
	if e != nil || len(initial.SpendingChoices) != 2 {
		t.Fatal(e, initial)
	}
	for i, q := range []string{"食費だけなら？", "じゃあ、日用品に絞って", "全費目で比較"} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), q, nil)
		if e != nil || len(r.Spending) != 2 || len(r.Sources) != 2 || !r.LocalPreview || r.Spending[0].Start != "2032-02-14" || r.Spending[1].Start != "2032-02-16" || len(r.Proposals) != 0 {
			t.Fatal(i, e, r)
		}
		if i == 0 {
			if r.Spending[0].Count != 0 || !strings.Contains(r.Text, "該当する購入") {
				t.Fatal(r)
			}
		} else if r.Spending[0].Later != 9 || r.Spending[1].EstimatedDue != 9 || r.Spending[1].Purchases != 0 {
			t.Fatal(r)
		}
	}
	if !reflect.DeepEqual(old, s) {
		t.Fatal("changed")
	}
	stale := s
	stale.Version = "other"
	if _, e := th.Discuss(t.Context(), stale, 4, "食費だけなら？", nil); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	if _, e := th.Discuss(t.Context(), s, 4, "別の質問", cardSteps(t, answer)); e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 5, "食費だけなら？", cardSteps(t, answer))
	if e != nil || r.LocalPreview || len(r.Spending) > 0 {
		t.Fatal(r, e)
	}
	var mixed Thread
	r, e = mixed.Discuss(t.Context(), s, 0, "予算も", cardSteps(t, a, `{"Query":{"Kind":"budgets","Start":"2032-02-14","End":"2032-02-14"}}`, answer))
	if e != nil || len(r.SpendingChoices) > 0 {
		t.Fatal(r, e)
	}
}
func TestOverlappingSpendingFollowup(t *testing.T) {
	s := spendingBook(t).Snapshot()
	var th Thread
	_, e := th.Discuss(t.Context(), s, 0, "範囲", cardSteps(t,
		`{"Query":{"Kind":"spending_period","Start":"2032-02-14","End":"2032-02-14"}}`,
		`{"Query":{"Kind":"spending","Start":"2032-02-14","End":"2032-02-15"}}`,
		`{"Answer":"比較"}`))
	if e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "socialだけなら？", nil)
	if e != nil || len(r.Spending) != 0 || len(r.SpendingChoices) != 2 || !strings.Contains(r.Text, "重なって") {
		t.Fatal(r, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, r.SpendingChoices[1], nil)
	if e != nil || len(r.Spending) != 2 || r.Spending[0].Start != "2032-02-14" || r.Spending[1].End != "2032-02-15" || r.Spending[0].Category != "social" {
		t.Fatal(r, e)
	}
}
