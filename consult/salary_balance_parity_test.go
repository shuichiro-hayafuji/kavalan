package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 3272a77 の給与、画面での各期末と給料日前、相談の照会結果を比較する。
func TestSalaryBalanceParity(t *testing.T) {
	h := sha256.New()
	for _, start := range []string{"2031-12-30", "2032-02-28"} {
		end, next := "2032-01-02", "2032-01-01"
		if start == "2032-02-28" {
			end, next = "2032-03-02", "2032-03-01"
		}
		for _, anchor := range []int{1, 2, 15} {
			for _, day := range []string{start, next, end} {
				for _, status := range []string{"estimated", "confirmed", "unknown"} {
					for _, n := range []int64{-2, 0, 9} {
						for _, mode := range []string{"direct", "linked", "included", "both"} {
							s := Snapshot{Start: start, End: end, Anchor: anchor, Version: "book", Opening: 2, Budgets: []Budget{{"living", "食費", start, end, 4, 0, "daily", ""}}, Facts: []Fact{{ID: "pay", Category: "給与", Date: day, Yen: yen(n), Confidence: status}, {ID: "out", Category: "支出", Date: day, Yen: yen(-5), Confidence: "confirmed"}}}
							switch mode {
							case "linked":
								s.linked = map[string]string{"pay": "csv/x"}
								s.Facts = append(s.Facts, Fact{ID: "csv/x", Category: "振込", Date: day, Yen: yen(n), Confidence: "confirmed"})
							case "included":
								if day != start || status != "confirmed" {
									continue
								}
								s.AsOf = start + "T09:00:00+09:00"
								s.BalanceSource = "fixture"
								s.Evidence = map[string]Evidence{"pay": {Included: true}}
							case "both":
								s.Facts = append(s.Facts, Fact{ID: "other", Category: "給与", Date: day, Yen: yen(3), Confidence: "confirmed"})
							}
							o, e := s.Cashflow()
							if e != nil {
								t.Fatal(e)
							}
							data := []any{s.salaryPayments(), o.MonthEnds, o.PeriodEnds, o.BeforePaydays}
							for _, kind := range []string{"month_ends", "period_ends", "before_paydays"} {
								r, e := s.Select(Query{kind, start, end, ""})
								if e != nil {
									t.Fatal(e)
								}
								data = append(data, r.BalanceDates)
							}
							if err := json.NewEncoder(h).Encode(data); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "46af526f10dbe341e6ad0c4c7916c6732c24fe25b66ed59ed3ad505098d729c2" {
		t.Fatal(got)
	}
}
