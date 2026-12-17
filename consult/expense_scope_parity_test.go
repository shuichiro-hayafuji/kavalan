package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 4ee64fc のカード別、支払月別の試算を期限の前後で比較する。
func TestExpenseScopeParity(t *testing.T) {
	h := sha256.New()
	s := fundingFixture()
	s.Schedule.Rules = []Series{cardSeries("pending")}
	s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-02-15", Amount: 4}}
	plan, e := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range plan.Rows {
		s.Facts = append(s.Facts, r.Fact)
	}
	s.Facts = append(s.Facts, Fact{ID: "manual", Category: "単発", Date: "2032-02-14", Yen: yen(-9), Confidence: "unknown"})
	for _, scope := range []*CardMonth{nil, {"A", "2032-02"}, {"B", "2032-02"}, {"A", "2032-03"}} {
		for _, end := range []string{"2032-02-13", "2032-02-14", "2032-02-15", s.End} {
			for _, all := range []bool{true, false} {
				base, err := s.base()
				if err != nil {
					t.Fatal(err)
				}
				flags := map[string]bool{}
				count, total, err := s.pendingThrough(base, all, scope, flags, end)
				if err := json.NewEncoder(h).Encode([]any{base, flags, count, total, fmt.Sprint(err)}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "4442969023006ef26e52eed248e0dc48c3f1bfa11f97a5486cb4363a17e66782" {
		t.Fatal(got)
	}
}
