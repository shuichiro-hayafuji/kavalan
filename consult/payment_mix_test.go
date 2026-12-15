package consult

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestPaymentMix(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Facts = append(s.Facts, Fact{"debit", "支払", "2032-02-14", yen(-2), "confirmed"})
	s.Facts[1].Confidence = "estimated"
	s.AsOf = "2032-02-13T13:30:00+09:00"
	s.BalanceSource = "fixture"
	s.Evidence = map[string]Evidence{"charge": {Included: true, Source: "private-bank"}}
	before, e := s.Compare(nil)
	if e != nil {
		t.Fatal(e)
	}
	s.Purchases = []Purchase{
		{"private-a", "s", "2032-02-14", "charge", "charge", "品名", 4},
		{"private-b", "f", "2032-02-14", "charge", "charge", "品名", 3},
		{"private-c", "s", "2032-02-14", "atm", "atm", "品名", 5},
		{"private-d", "s", "2032-02-14", "card", "card", "品名", 8},
		{"private-e", "s", "2032-02-14", "debit", "debit", "品名", 2},
	}
	s.Budgets[1].Spent = 20
	old := clone(s)
	after, e := s.Compare(nil)
	if e != nil || !reflect.DeepEqual(before.Required, after.Required) {
		t.Fatal("二重出金", e)
	}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, `{"Query":{"Kind":"payment_mix_period","Start":"2032-02-14","End":"2032-02-14"}}`, `{"Answer":"集計しました"}`))
	if e != nil || len(r.Spending) != 1 {
		t.Fatal(e, r)
	}
	row := r.Spending[0]
	m := row.Mix
	if row.Purchases != 22 || row.Later != 8 || m == nil || m.Debit != 2 || m.Charge != 7 || m.ATM != 5 || m.Prior != 0 || m.Budget != nil || !reflect.DeepEqual(m.Transfers, &TransferTotals{Charge: 15, ATM: 10, Excluded: 15, Estimated: 10, Count: 2}) {
		t.Fatal(row, m)
	}
	filtered, e := th.Discuss(t.Context(), s, 1, "socialだけなら？", nil)
	if e != nil || len(filtered.Spending) != 1 || !filtered.LocalPreview {
		t.Fatal(e, filtered)
	}
	row = filtered.Spending[0]
	m = row.Mix
	if row.Purchases != 19 || m == nil || m.Charge != 4 || m.Transfers != nil || !reflect.DeepEqual(m.Budget, &BudgetTotals{25, 20, 5}) {
		t.Fatal(row, m)
	}
	data, _ := json.Marshal(filtered)
	for _, word := range []string{"private-", "品名", "PaymentID", "Transfers", "BudgetID"} {
		if strings.Contains(string(data), word) {
			t.Fatal(word)
		}
	}
	part, e := s.Select(Query{"payment_mix", "2032-02-14", "2032-02-16", "social"})
	if e != nil || len(part.Spending) != 2 || part.Spending[0].Mix.Prior != 9 || part.Spending[0].Mix.Budget != nil || part.Spending[1].Earlier != 8 || !reflect.DeepEqual(old, s) {
		t.Fatal(e, part)
	}
}

func TestPaymentMixOverflow(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{{"a", "f", s.Start, "charge", "charge", "見本", 1}, {"b", "f", s.Start, "atm", "atm", "見本", 1}}
	payments := map[string]Fact{"charge": {Yen: yen(-math.MaxInt64), Date: s.Start}, "atm": {Yen: yen(-1), Date: s.Start}}
	if _, e := s.paymentMix(SpendingSummary{Start: s.Start, End: s.End}, nil, payments); e != ErrCandidate {
		t.Fatal(e)
	}
}
