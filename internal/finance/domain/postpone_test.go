package domain

import "testing"

func TestMoveCardPurchase(t *testing.T) {
	a, z := Bill{Card: "A", Payment: "2032-12-15", Amount: 20}, Bill{Card: "A", Payment: "2033-01-15", Amount: 10}
	w := BillWindow{Start: a.Payment, End: z.Payment, Bills: []Bill{a, z}, Settled: map[string]bool{}}
	p := Purchase{ID: "p", Method: "card", PaymentID: a.Key(), Amount: 8}
	fee := int64(2)
	before, after, e := w.Postpone(p, a.Key(), z.Key(), &fee)
	if e != nil || before.Amount != 12 || after.Amount != 20 || w.Bills[0].Amount != 20 || w.Bills[1].Amount != 10 {
		t.Fatal(before, after, e)
	}
	for _, id := range []string{a.Key(), z.Key()} {
		w.Settled[id] = true
		if _, _, e = w.Postpone(p, a.Key(), z.Key(), &fee); e != ErrSchedule {
			t.Fatal("settled", id)
		}
		delete(w.Settled, id)
	}
	for _, bad := range []Bill{{Card: "A", Payment: "2032-11-15"}, {Card: "A", Payment: "2033-01-15", Confirmed: true}, {Card: "B", Payment: z.Payment}, {Card: "A", Payment: z.Payment, Amount: 999999990}, {Card: "A", Payment: ""}} {
		w.Bills[1] = bad
		if _, _, e = w.Postpone(p, a.Key(), bad.Key(), &fee); e != ErrSchedule {
			t.Fatal(bad)
		}
	}
}
