package consult

import (
	"errors"
	"reflect"
	"testing"
)

func purchasePair(t *testing.T) *Book {
	t.Helper()
	b := spendingBook(t)
	for i, id := range []string{"a", "b"} {
		p := Purchase{id, "f", "2032-02-14", "card", "purchase/" + id, id, int64(i + 6)}
		r, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Purchase: &PurchaseChange{Purchase: p, PaymentDate: "2032-02-16"}})
		if e != nil || r.ID == "" {
			t.Fatal(e)
		}
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, id}); e != nil {
			t.Fatal(e)
		}
	}
	return b
}

func TestAssignCardPurchases(t *testing.T) {
	b := purchasePair(t)
	s := b.Snapshot()
	in := ScheduleInput{Version: s.Version, Bills: []Bill{{Card: "X", Payment: "2032-02-16", Amount: 13, Confirmed: true}}}
	r, e := b.ReviewSchedule(in)
	if e != nil || r.ID != "" || len(r.Unresolved) != 2 {
		t.Fatal("要確認", e)
	}
	const target = "bill/X/2032-02"
	in.Assignments = []Assignment{{"a", target}, {"b", target}}
	r, e = b.ReviewSchedule(in)
	if e != nil || r.ID == "" || len(r.Assigned) != 2 || !reflect.DeepEqual(r.Before.Forecast.Days, r.After.Forecast.Days) {
		t.Fatal("差額", e)
	}
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("確認前に登録")
	}
	c := ConfirmImport{r.ID, s.Version, "assign"}
	saved, e := b.Import(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(c); e != nil {
		t.Fatal(e)
	}
	if _, e = b.ReviewSchedule(in); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	current := b.Snapshot()
	l, e := current.Ledger()
	if e != nil || len(l.Automatic) != 0 || !reflect.DeepEqual(s.Budgets, l.Budgets) || l.Periods[0].Purchases != 13 || l.Periods[1].Purchases != 0 {
		t.Fatal("予算", e)
	}
	for _, p := range l.Purchases {
		if p.PaymentID != target {
			t.Fatal(p)
		}
	}
	in.Assignments = nil
	in.Version = saved.Version
	in.Bills[0].Amount = 12
	if _, e = b.ReviewSchedule(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("減額", e)
	}
}

func TestAssignBounds(t *testing.T) {
	b := purchasePair(t)
	const target = "bill/X/2032-02"
	in := ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{{Card: "X", Payment: "2032-02-16", Amount: 12}}}
	for _, bad := range [][]Assignment{
		{{"a", target}, {"a", "separate"}},
		{{"a", "absent"}},
		{{"none", target}},
		{{"a", target}, {"b", target}},
	} {
		in.Assignments = bad
		if _, e := b.ReviewSchedule(in); e == nil {
			t.Fatal(bad)
		}
	}
	in.Assignments = []Assignment{{"a", target}, {"b", "separate"}}
	r, e := b.ReviewSchedule(in)
	if e != nil || r.ID == "" || len(r.Assigned) != 1 {
		t.Fatal("部分選択", e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "part"}); e != nil {
		t.Fatal(e)
	}
	in.Version = b.Snapshot().Version
	in.Assignments = []Assignment{{"b", target}}
	in.Bills[0].Amount = 13
	rule := cardSeries("fixed")
	rule.First = "2032-02-13"
	rule.Last = rule.First
	rule.Card = "X"
	rule.Yen = -2
	in.Rules = []Series{rule}
	in.Bills[0].Included = map[string]int64{"fixed/2032-02": 2}
	if _, e = b.ReviewSchedule(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("内訳超過", e)
	}
	in.Bills[0].Amount = 15
	if r, e = b.ReviewSchedule(in); e != nil || r.ID == "" {
		t.Fatal("内訳一致", e)
	}
}

func TestBillBeforePurchase(t *testing.T) {
	b := spendingBook(t)
	r, e := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{{Card: "A", Payment: "2032-02-16", Amount: 10}}})
	if e != nil {
		t.Fatal(e)
	}
	v, e := b.Import(ConfirmImport{r.ID, r.Version, "bill"})
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := b.Snapshot().Ledger()
	if e != nil || len(ledger.BillDates) != 1 {
		t.Fatal("dates", e)
	}
	p := Purchase{"a", "f", "2032-02-14", "card", "purchase/a", "昼食", 6}
	in := Intake{Version: v.Version, Purchase: &PurchaseChange{Purchase: p, PaymentDate: "2032-02-15"}}
	if _, e = b.ReviewFacts(in); !errors.Is(e, ErrCandidate) {
		t.Fatal("unconfirmed", e)
	}
	in.Purchase.SeparateBill = true
	if preview, e := b.ReviewFacts(in); e != nil || preview.ID == "" {
		t.Fatal("separate", e)
	}
	in.Purchase.SeparateBill = false
	in.Purchase.Purchase.PaymentID = "bill/A/2032-02"
	if preview, e := b.ReviewFacts(in); e != nil || preview.ID == "" || len(preview.AfterLedger.Automatic) != 0 {
		t.Fatal("included", e)
	}
}
