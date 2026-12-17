package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 3c99bb7 の候補、過去の選択、照合理由と並び順を比較する。
func TestMonthlyMatchesParity(t *testing.T) {
	h := sha256.New()
	m := merchant{"card", "A", "Video Plus"}
	hist := []Observation{{Date: "2032-01-01", Amount: 7}, {Date: "2032-02-01", Amount: 9}}
	for _, value := range []int64{0, 9} {
		key := monthlyKey(m, value)
		other := monthlyKey(m, 9-value)
		for _, choice := range []string{"", "once", "continue", "cancelled"} {
			for _, ruleID := range []string{"unknown", "monthly-" + key + "-part-1", "monthly-" + other + "-part-2", "reused"} {
				for _, last := range []string{"", "2032-02-14", "2032-02-15"} {
					for _, cat := range []string{" video   PLUS ", "other"} {
						for _, card := range []string{"A", "B"} {
							for _, included := range []bool{true, false} {
								s := fixture()
								s.ForecastStart = "2032-02-15"
								s.Schedule.Monthly = map[string]string{other: choice}
								s.Schedule.BundleLinks = []BundleLink{{Part: "monthly-" + other + "-part-1", Rule: "reused"}}
								s.Schedule.Rules = []Series{{ID: ruleID, Category: cat, Last: last, Card: card, Yen: -9}, {ID: "income", Category: m.Name, Yen: 10}, {ID: "another", Category: m.Name, Yen: -8}}
								s.Facts = []Fact{{ID: "id", Category: cat, Date: s.End, Yen: yen(-3), Confidence: "confirmed"}, {ID: "bill/a", Category: m.Name, Date: s.End, Yen: yen(-7), Confidence: "confirmed"}, {ID: "old", Category: m.Name, Date: s.Start, Yen: yen(-8), Confidence: "confirmed"}, {ID: "new", Category: m.Name, Date: s.ForecastStart, Yen: yen(-2), Confidence: "estimated"}}
								s.Evidence = map[string]Evidence{"id": {Included: included}}
								c := s.monthlyEvidence(m, value, hist, "2032-03-01")
								raw, e := json.Marshal(c)
								if e != nil {
									t.Fatal(e)
								}
								fmt.Fprintln(h, string(raw))
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "6ea5f4fba9a111345b42b87bc66c37b11a8980e3e6fefcbe0f16f40bcb3af772" {
		t.Fatal(got)
	}
}
