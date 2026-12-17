package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 0be30c7 と、通常の残高、カードのみの試算、単発分を含む試算、対象の明細を比較する。
func TestAwaitingTrialParity(t *testing.T) {
	h := sha256.New()
	for _, cards := range []bool{false, true} {
		for _, date := range []string{"", "2032-02-13", "2032-02-15", "2032-02-16", "2032-03-01"} {
			for _, n := range []*int64{nil, yen(-9), yen(0), yen(1)} {
				for _, confidence := range []string{"unknown", "estimated"} {
					if confidence == "estimated" && (date == "" || n == nil) {
						continue
					}
					s := fundingFixture()
					if cards {
						s.Schedule.Rules = []Series{cardSeries("pending")}
						s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-02-15", Amount: 4}}
						plan, e := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
						if e != nil {
							t.Fatal(e)
						}
						for _, r := range plan.Rows {
							s.Facts = append(s.Facts, r.Fact)
						}
					}
					s.Facts = append(s.Facts, Fact{ID: "manual", Category: "単発", Date: date, Yen: n, Confidence: confidence})
					o, e := s.Cashflow()
					if e != nil {
						t.Fatal(e)
					}
					if cards && o.CardRisk == nil {
						t.Fatal("missing card")
					}
					raw, e := json.Marshal([]any{o.Planned, o.CardRisk, o.AwaitingExpenses, o.AwaitingUnavailable})
					if e != nil {
						t.Fatal(e)
					}
					fmt.Fprintln(h, string(raw))
					for _, end := range []string{"2032-02-14", "2032-02-15", s.End} {
						for _, all := range []bool{true, false} {
							base, e := s.base()
							if e != nil {
								t.Fatal(e)
							}
							applied := map[string]bool{}
							count, total, e := s.pendingThrough(base, all, nil, applied, end)
							if e != nil {
								t.Fatal(e)
							}
							data, e := json.Marshal(base)
							if e != nil {
								t.Fatal(e)
							}
							fmt.Fprintf(h, "%d %d %v %s\n", count, total, applied, data)
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "f99173d34f8707a7e42ec990790ff6c75b9f469a77398d488c1c10d3a3240986" {
		t.Fatal(got)
	}
}
