package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 8480152 の公開用の差分とエラーを固定。期間の途中から始まる予算と末尾の短い期間を含む。
func TestNewBudgetPeriodParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, anchor := range []int{1, 15, 28, 29} {
		for _, occupied := range []bool{false, true} {
			s := Snapshot{Start: "2032-01-01", ForecastStart: "2032-01-19", End: "2032-04-04", Anchor: anchor}
			if occupied {
				s.Budgets = []Budget{{ID: "old", Start: "2032-02-29", End: "2032-03-01", Category: "食費"}}
			}
			for _, cat := range []string{"食費", " 食費", "日用品"} {
				q := Query{Category: cat, Start: s.since(), End: s.End}
				slots, e := s.slots(q)
				if err := enc.Encode([]any{slots, fmt.Sprint(e)}); err != nil {
					t.Fatal(err)
				}
				for _, start := range []string{"2032-01-19", "2032-02-01", "2032-02-15", "2032-02-28", "2032-04-01"} {
					for _, m := range []string{"daily", "rate", "hold", "dated", "unknown"} {
						for _, day := range []string{"", "2032-02-29", "2032-02-30"} {
							for _, n := range []int64{-1, 0, 9, 999999999, 1000000000} {
								d, e := s.newDifference(NewBudgetRow{Category: cat, Start: start, Mode: m, Payment: day, Yen: &n})
								if err := enc.Encode([]any{d, fmt.Sprint(e)}); err != nil {
									t.Fatal(err)
								}
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "50f2427c4a1127d96fa4fb27bb37467832ddb4e66807d30522e3ca0e7b87eb35" {
		t.Fatal(got)
	}
}
