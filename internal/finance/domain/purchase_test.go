package domain

import "testing"

func TestPurchaseAllocation(t *testing.T) {
	const day = "2032-02-13"
	amount := int64(-40)
	s := PurchaseLedger{Start: day, End: day, Facts: []Fact{{ID: "bank", Date: day, Yen: &amount, Confidence: "confirmed"}},
		Budgets:   []Budget{{ID: "food", Start: day, End: day, Spent: 33}},
		Purchases: []Purchase{{ID: "one", Label: "fixture", Use: day, Method: "card", Amount: 33, BudgetID: "food", PaymentID: "bank"}}}
	for method, allowed := range map[string][3]bool{"card": {false, true, true}, "debit": {false, true, false}, "charge": {true, true, false}, "atm": {true, true, false}} {
		s.Purchases[0].Method = method
		for i, paid := range []string{"2032-02-12", day, "2032-02-14"} {
			s.Facts[0].Date = paid
			if err := s.CheckAllocations(nil); (err == nil) != allowed[i] {
				t.Fatalf("%s %s: %v", method, paid, err)
			}
		}
	}
	s.Purchases[0].Method = "card"
	s.Purchases = append(s.Purchases, s.Purchases[0])
	s.Purchases[1].Amount = 1
	s.Budgets[0].Spent = 34
	if s.CheckAllocations(nil) != ErrPurchase {
		t.Fatal("duplicate")
	}
	s.Purchases[1].ID = "two"
	if err := s.CheckAllocations(nil); err != nil {
		t.Fatal(err)
	}
	s.Budgets[0].Spent = 33
	if s.CheckAllocations(nil) != ErrPurchase {
		t.Fatal("budget")
	}
	s.Purchases = s.Purchases[:1]
	const key = "bill/test/2032-02"
	s.Purchases[0].PaymentID = key
	s.Linked = map[string]string{key: "bank"}
	s.Bills = []Bill{{Card: "test", Payment: s.Facts[0].Date, Amount: 40, Included: map[string]int64{"monthly": 4}}}
	s.Fees = map[string]int64{key: 2}
	caps := map[string]PaymentCapacity{}
	if err := s.CheckAllocations(caps); err != nil || len(caps) != 1 || caps["bank"] != (PaymentCapacity{Assigned: 39, Remaining: 1, Method: "card", Bill: true}) {
		t.Fatal(err, caps)
	}
	s.Fees[key] = 4
	if s.CheckAllocations(nil) != ErrPurchase {
		t.Fatal("fee")
	}
	s.Fees[key] = 37
	if s.CheckAllocations(nil) != ErrSchedule {
		t.Fatal("included")
	}
}
