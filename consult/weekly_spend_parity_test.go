package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"
)

// ddd3a92で記録した90条件の週次集計と照合する。
func TestWeeklySpendParity(t *testing.T) {
	h := sha256.New()
	for _, date := range []string{"2032-02-09", "2032-02-15", "2032-02-16"} {
		for _, detail := range []string{"", "plans", "budget", "meals", "weight"} {
			for mode := range 6 {
				b := spendingBook(t)
				s := &b.state
				s.Budgets = []Budget{{ID: "a", Category: "fixture", Start: "2032-02-01", End: "2032-02-14", Limit: 50, Spent: 8}, {ID: "b", Category: "fixture", Start: "2032-02-15", End: "2032-03-14", Limit: 100, Spent: 7}}
				s.Purchases = []Purchase{{ID: "one", BudgetID: "a", Use: "2032-02-09", Method: "card", PaymentID: "card", Amount: 8}, {ID: "two", BudgetID: "b", Use: "2032-02-15", Method: "atm", PaymentID: "atm", Amount: 5}, {ID: "three", BudgetID: "b", Use: "2032-02-16", Method: "debit", Amount: 2}}
				switch mode {
				case 1:
					s.Purchases[0].Use = "2032-02-08"
				case 2:
					s.Purchases[0].Amount = 0
				case 3:
					s.Purchases[0].BudgetID = "none"
				case 4:
					s.Purchases[0].Amount = math.MaxInt64
				case 5:
					s.Purchases = nil
				}
				before := b.Snapshot()
				result, e := b.Week(date, detail)
				if !reflect.DeepEqual(b.Snapshot(), before) {
					t.Fatal("changed")
				}
				if err := json.NewEncoder(h).Encode(result); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintln(h, e)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "0b558c17d6329c55a63640408ccf4f2222d8feea5ceea3de663754acc4599ffc" {
		t.Fatal(got)
	}
}
