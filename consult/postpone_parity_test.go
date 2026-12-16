package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// f91c666の144条件で請求、購入、手数料、変更の可否を照合する。
func TestPostponeParity(t *testing.T) {
	h := sha256.New()
	const from = "bill/A/2032-02"
	const to = "bill/A/2032-03"
	for _, fee := range []*int64{nil, yen(-1), yen(0), yen(3), yen(999999990), yen(999999999)} {
		for _, amount := range []int64{1, 8, 9} {
			for mode := range 8 {
				s := Snapshot{Start: "2032-01-15", End: "2032-04-14", Purchases: []Purchase{{ID: "one", Use: "2032-01-25", Amount: amount, Method: "card", PaymentID: from}}}
				s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-02-12", Amount: 8}, {Card: "A", Payment: "2032-03-12", Amount: 5}}
				q := Postpone{"one", from, to, fee}
				switch mode {
				case 1:
					s.linked = map[string]string{from: "bank"}
				case 2:
					s.Evidence = map[string]Evidence{to: {Included: true}}
				case 3:
					s.Schedule.Bills[0].Confirmed = true
				case 4:
					s.Schedule.Bills[1].Card = "B"
					q.To = "bill/B/2032-03"
				case 5:
					s.ForecastStart = "2032-02-13"
				case 6:
					s.Schedule.PostponementFees = map[string]int64{to: 1}
				case 7:
					s.Purchases[0].Method = "debit"
				}
				before := clone(s)
				keys := s.movableBills()
				bills, move, e := s.postpone(q)
				if e != nil && (!reflect.DeepEqual(s.Purchases, before.Purchases) || !reflect.DeepEqual(s.Schedule.PostponementFees, before.Schedule.PostponementFees)) {
					t.Fatal("partial")
				}
				if e := json.NewEncoder(h).Encode([]any{keys, bills, move, s.Purchases, s.Schedule.PostponementFees}); e != nil {
					t.Fatal(e)
				}
				fmt.Fprintln(h, e)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "f1fb7c60da5b20f9d65f2bea52cba7a951317bdf183e4fb959ea8f73bdeb6780" {
		t.Fatal(got)
	}
}
