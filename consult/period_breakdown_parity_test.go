package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 8061125 の期間別残高、本人向け内訳、部分期間の照会と不足の説明を比較する。
func TestPeriodBreakdownParity(t *testing.T) {
	h := sha256.New()
	dates := []string{"2032-02-13", "2032-02-14", "2032-02-15", "2032-02-16"}
	for _, opening := range []int64{0, 5, 50} {
		for _, anchor := range []int{1, 14, 15, 16} {
			for _, status := range []string{"confirmed", "estimated", "unknown"} {
				s := fixture()
				s.Opening, s.Anchor = opening, anchor
				s.Facts = []Fact{{ID: "in", Category: "取引", Date: dates[1], Yen: yen(8), Confidence: status}, {ID: "out", Category: "取引", Date: dates[1], Yen: yen(-7), Confidence: "confirmed"}, {ID: "later", Category: "支出", Date: s.End, Yen: yen(-6), Confidence: "estimated"}, {ID: "unknown", Category: "未定", Date: "", Yen: nil, Confidence: "unknown"}}
				s.Budgets = []Budget{{"food", "取引", s.Start, s.End, 8, 0, "daily", ""}}
				o, err := s.Cashflow()
				if err != nil {
					t.Fatal(err)
				}
				for i, start := range dates {
					for _, end := range dates[i:] {
						r, err := s.Select(Query{"period_cash", start, end, ""})
						if err != nil {
							t.Fatal(err)
						}
						if err := json.NewEncoder(h).Encode([]any{o.PeriodBalances, r.BalanceDates, r.BalanceDates.RiskSummary()}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "b08ecc46524a34a9d9793e808b2f3c2e8f024bce009a3437307a1ed34e773e14" {
		t.Fatal(got)
	}
}
