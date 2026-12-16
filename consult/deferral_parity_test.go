package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// 1b1915cの360条件で、引き落とし時点と不足額を比較する。
func TestDeferralParity(t *testing.T) {
	h := sha256.New()
	for _, mode := range []string{"daily", "hold", "dated"} {
		for _, amount := range []int64{0, 1, 19, 20, 21} {
			for _, fee := range []int64{-1, 0, 2} {
				for _, date := range []string{"2032-02-13", "2032-02-14", "2032-03-17", "2032-03-18"} {
					for _, twice := range []bool{false, true} {
						s := fundingFixture()
						b := &s.Budgets[0]
						b.Mode = mode
						if mode != "dated" {
							b.Payment = ""
						}
						before := clone(s)
						q := FundingRequest{Version: s.Version, Moves: []Deferral{{"home", date, amount, fee}}}
						if twice {
							q.Moves = append(q.Moves, q.Moves[0])
						}
						result, e := s.Funding(q)
						if !reflect.DeepEqual(s, before) {
							t.Fatal("changed")
						}
						if err := json.NewEncoder(h).Encode(result); err != nil {
							t.Fatal(err)
						}
						fmt.Fprintln(h, e)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "35258fc3cd5015aead1f45754adfd7fbcc7c6c4dbfe335298bebe8d3bf75e1c5" {
		t.Fatal(got)
	}
}
