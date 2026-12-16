package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 3f2cec1 で取得した93条件の判定と残額を比較する。
func TestPurchaseParity(t *testing.T) {
	h := sha256.New()
	encode := func(v any) {
		if err := json.NewEncoder(h).Encode(v); err != nil {
			t.Fatal(err)
		}
	}
	base := splitInvoiceFixture(t)
	for _, fee := range []int64{0, 1, 2, 7, 15, 41} {
		for _, amount := range []int64{0, 1, 2, 11, 26, 30, 40, 41} {
			s := clone(base)
			row := s.Purchases[0]
			s.Schedule.PostponementFees = map[string]int64{row.PaymentID: fee}
			row.Amount = amount
			_, err := s.applyPurchase(PurchaseChange{Purchase: row})
			encode(fmt.Sprint(err))
			capacity := map[string]PaymentCapacity{}
			err = s.checkAllocations(capacity)
			encode(fmt.Sprint(err))
			if err == nil {
				encode(capacity)
			}
		}
	}
	for _, method := range []string{"debit", "atm", "card", "charge", "other"} {
		for _, day := range []string{"2032-02-12", "2032-02-13", "2032-02-14"} {
			for _, paid := range []string{"2032-02-12", "2032-02-13", "2032-02-14"} {
				s := Snapshot{Start: "2032-02-01", End: "2032-02-29", Facts: []Fact{{ID: "payment", Category: "test", Date: paid, Yen: yen(-40), Confidence: "confirmed"}},
					Budgets:   []Budget{{ID: "b", Category: "food", Start: "2032-02-01", End: "2032-02-29", Spent: 33}},
					Purchases: []Purchase{{ID: "p", BudgetID: "b", Use: day, PaymentID: "payment", Method: method, Label: "fixture", Amount: 33}}}
				capacity := map[string]PaymentCapacity{}
				err := s.checkAllocations(capacity)
				encode(fmt.Sprint(err))
				if err == nil {
					encode(capacity)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "078e71f7d41f1e46f4b3cf0b065fbd4038c82c296d1f39d5ef784e64270de321" {
		t.Fatal(got)
	}
}
