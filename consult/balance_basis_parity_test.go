package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// af93383 での残高照会4種を、開始日と終了日を変えて照合する。
func TestBalanceBasisParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, s := range []Snapshot{fundingFixture(), fixture(), splitInvoiceFixture(t), mealBillFixture(t)} {
		base, _ := time.Parse(time.DateOnly, s.since())
		for _, kind := range []string{"period_cash", "month_ends", "period_ends", "before_paydays"} {
			for _, from := range []int{0, 1, 2} {
				for _, n := range []int{0, 1, 3, 7, 15, 28, 45} {
					start := min(s.End, base.AddDate(0, 0, from).Format(time.DateOnly))
					end := min(s.End, base.AddDate(0, 0, from+n).Format(time.DateOnly))
					q := Query{Kind: kind, Start: start, End: end}
					v, e := s.Select(q)
					if e != nil || v.BalanceDates == nil {
						t.Fatal(q, e)
					}
					if e = enc.Encode(v.BalanceDates); e != nil {
						t.Fatal(e)
					}
					fmt.Fprintln(h, v.BalanceDates.Description(kind))
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "25eb9d878d8bf705492ec54bbf67e13ee860800f858bebc66169f46f1e7a414e" {
		t.Fatal(got)
	}
}
