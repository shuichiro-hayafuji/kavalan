package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 34b689c の日別の収支、補填、日末と引落時の不足、期間照会を比較する。
func TestDailyImpactParity(t *testing.T) {
	h := sha256.New()
	for _, opening := range []int64{0, 5, 50} {
		for _, anchor := range []int{1, 14, 15, 16} {
			for _, day := range []string{"2032-02-13", "2032-02-14", "2032-02-15", "2032-02-16"} {
				for _, mode := range []string{"daily", "hold", "unknown"} {
					for _, status := range []string{"confirmed", "estimated", "unknown"} {
						s := fixture()
						s.Opening, s.Anchor = opening, anchor
						s.Facts = []Fact{{ID: "in", Category: "入金", Date: day, Yen: yen(8), Confidence: status}, {ID: "out", Category: "出金", Date: "2032-02-14", Yen: yen(-7), Confidence: "confirmed"}, {ID: "later", Category: "支出", Date: s.End, Yen: yen(-6), Confidence: "estimated"}, {ID: "missing", Category: "未定", Date: "", Yen: nil, Confidence: "unknown"}}
						s.Budgets = []Budget{{"food", "食費", s.Start, s.End, 8, 0, mode, ""}}
						o, err := s.Cashflow()
						if err != nil {
							t.Fatal(err)
						}
						r, err := s.Select(Query{"period_cash", s.Start, s.End, ""})
						if err != nil {
							t.Fatal(err)
						}
						if err := json.NewEncoder(h).Encode([]any{o.Impact, o.RequiredAlerts, o.PlannedAlerts, o.RequiredFunding, o.PlannedFunding, o.PeriodBalances, r.BalanceDates}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "5e5de6c11b0a0ddef4969b386fab3767fa06c64d2a957615c280e3543721220f" {
		t.Fatal(got)
	}
}
