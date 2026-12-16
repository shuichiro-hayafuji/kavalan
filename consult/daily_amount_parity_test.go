package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

// 4761e6b の相談文、試算の全項目、再入力の要否、エラーを比較する。
func TestDailyAmountParity(t *testing.T) {
	h := sha256.New()
	success, offsets := 0, 0
	for _, start := range []string{"", "2032-02-29", "2032-03-01"} {
		for _, payment := range []string{"2032-02-28", "2032-02-29", "2032-03-01", "2032-03-02"} {
			for _, spent := range []int64{0, 7} {
				s := fixture()
				s.Start, s.End = "2032-02-28", "2032-03-01"
				s.Opening = 11
				s.Facts = nil
				s.Budgets = []Budget{{"f", "食費", s.Start, s.End, 35, spent, "daily", ""}, {"s", "会費", s.Start, s.End, 12, 3, "dated", payment}, {"o", "雑費", s.Start, s.End, 2, 0, "hold", ""}}
				if start != "" {
					s.ForecastStart = start
					s.AsOf = start + "T00:00:00+09:00"
					s.BalanceSource = "試験"
				}
				for _, kind := range []unitKind{dailyRate, remainingLimit, periodLimit} {
					for _, n := range []int64{0, 3, 11, 24, math.MaxInt64} {
						for _, id := range []string{"", "s", "o"} {
							r, again, e := s.calculateUnit(budgetUnit{"f", id, kind}, n, "試算")
							if e == nil && len(r.Proposals) > 0 {
								success++
								if len(r.Proposals[0].Input.Changes) > 1 {
									offsets++
								}
							}
							raw, err := json.Marshal(r)
							if err != nil {
								t.Fatal(err)
							}
							fmt.Fprintf(h, "%s %v %v\n", raw, again != nil, e)
						}
					}
				}
			}
		}
	}
	if success == 0 || offsets == 0 {
		t.Fatal(success, offsets)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "60b4cd9310c1939d56c038a509232bd8344024c3ec8bc2d8fc07aa6f60a1fd1f" {
		t.Fatal(got)
	}
}
