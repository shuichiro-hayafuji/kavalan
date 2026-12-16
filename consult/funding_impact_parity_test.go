package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// ec1eb65で得た192条件の支払い延期と入金除外の影響を照合する。
func TestFundingImpactParity(t *testing.T) {
	h := sha256.New()
	for _, opening := range []int64{0, 4, 8, 12, 16, 20, 24, 32} {
		for _, income := range []int64{0, 7, 15, 30} {
			for _, fee := range []int64{0, 1, 5} {
				for _, matched := range []bool{true, false} {
					project := func(day string, amount, pay int64) forecast.Report {
						r, e := forecast.Project("2032-02-12", "2032-03-15", 15, opening, []forecast.Event{
							{ID: "pay", Date: "2032-03-01", Yen: yen(pay)},
							{ID: "bill", Date: day, Yen: yen(-amount)},
							{ID: "base", Date: "2032-02-16", Yen: yen(-10)},
						}, false)
						if e != nil {
							t.Fatal(e)
						}
						return r
					}
					a, z := project("2032-02-14", 12, income), project("2032-03-01", 12+fee, income)
					without := project("2032-03-01", 12+fee, 0)
					p := Postponed{After: "2032-03-01", Fee: fee}
					impact, err := domain.CompareIncome(z, without, summarizeFunding(z, ""))
					if err != nil {
						t.Fatal(err)
					}
					if err := json.NewEncoder(h).Encode([]any{p.compare(a, z, matched), impact}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "205a4a4195eed7334a8ddde9ebb451e6a5de14e5f6e4bd0518ced0df06579949" {
		t.Fatal(got)
	}
}
