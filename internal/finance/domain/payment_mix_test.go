package domain

import (
	"math"
	"testing"
)

func TestPaymentHistory(t *testing.T) {
	const first = "2032-02-14"
	const next = "2032-02-15"
	amount := int64(-10)
	s := PaymentHistory{Since: first, Linked: map[string]string{"source": "bank"},
		Payments:  map[string]Entry{"bank": {Fact: Fact{Date: first, Yen: &amount}, Included: true}},
		Purchases: []Purchase{{Use: first, PaymentID: "source", Amount: 4, Method: "charge"}, {Use: next, PaymentID: "bank", Amount: 3, Method: "charge"}}}
	got, e := s.Mix(first, first, next, "")
	if e != nil || got.Charge != 4 || got.Transfers == nil || *got.Transfers != (TransferTotals{Charge: 10, Count: 1, ChargeAssigned: 7, ChargeUnmatched: 3, Later: 3, Excluded: 10}) {
		t.Fatal(got, e)
	}
	got, e = s.Mix(next, next, next, "")
	if e != nil || got.Prior != 3 || got.Transfers != nil {
		t.Fatal(got, e)
	}
	s.Purchases[1].Amount = 7
	if _, e = s.Mix(first, first, next, ""); e != ErrPurchase {
		t.Fatal("overassigned")
	}
	s.Purchases[0].Amount = math.MaxInt64
	for _, method := range []string{"atm", "charge", "debit"} {
		for i := range s.Purchases {
			s.Purchases[i].Method = method
		}
		if _, e = s.Mix(first, next, next, ""); e != ErrPurchase {
			t.Fatal(method, e)
		}
	}
}
