package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// 0458a66で記録した144条件の購入方法と資金移動の集計を比較する。
func TestPaymentMixParity(t *testing.T) {
	h := sha256.New()
	for _, kind := range []string{"payment_mix", "payment_mix_pair", "payment_mix_period"} {
		for _, cat := range []string{"", "食費", "日用品"} {
			for variant := range 4 {
				for _, later := range []int64{1, 3, 7, 11} {
					s := spendingBook(t).Snapshot()
					s.Budgets = []Budget{{"first", "食費", s.Start, "2032-02-14", 10, 4, "dated", "2032-02-14"}, {"second", "日用品", "2032-02-15", s.End, 25, 5 + later, "dated", s.End}}
					s.Purchases = []Purchase{{"a", "first", "2032-02-14", "charge", "charge", "a", 4}, {"b", "second", "2032-02-15", "charge", "charge", "b", later}, {"c", "second", s.End, "atm", "atm", "c", 5}}
					switch variant {
					case 1:
						s.Facts[2].Confidence = "estimated"
					case 2:
						s.Evidence = map[string]Evidence{"charge": {Included: true, Source: "fixture"}}
						s.AsOf = "2032-02-13T13:30:00+09:00"
						s.BalanceSource = "fixture"
					case 3:
						s.Budgets = append(s.Budgets, Budget{"overlap", "食費", s.Start, "2032-02-14", 20, 0, "daily", ""})
					}
					q := Query{Kind: kind, Start: "2032-02-14", End: "2032-02-14", Category: cat}
					if kind == "payment_mix" {
						q.End = s.End
					}
					before := clone(s)
					got, e := s.Select(q)
					if !reflect.DeepEqual(s, before) {
						t.Fatal("changed")
					}
					if e != nil {
						t.Fatal(variant, kind, cat, e)
					}
					if err := json.NewEncoder(h).Encode(got.Spending); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "075048d9ca23176b0e8428ae6fcbb1138fad4bce2318f9e87a7b5c62a8604f65" {
		t.Fatal(got)
	}
}
