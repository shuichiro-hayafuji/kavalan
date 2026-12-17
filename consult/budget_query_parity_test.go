package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 1dc7866 での有効期間、休止、未設定、検索日の制限と残額を照合する。
func TestBudgetQueryParity(t *testing.T) {
	h := sha256.New()
	s := fixture()
	s.Budgets = []Budget{{"a", "食費", s.Start, "2032-02-14", 5, 7, "daily", ""}, {"b", "食費", "2032-02-15", s.End, 8, 2, "hold", ""}, {"c", "交通", s.Start, s.End, 3, 0, "daily", ""}}
	s.DefaultPolicies = map[string]string{"食費": "共通"}
	s.Policies = map[string]string{"a": "今期"}
	for _, pause := range []bool{false, true} {
		w := PolicyWindow{Category: "食費", Start: "2032-02-14", End: "2032-02-15", Pause: pause}
		if !pause {
			w.Text = "一時"
		}
		s.PolicyWindows = []PolicyWindow{w}
		for _, since := range []string{"", "2032-02-15"} {
			s.ForecastStart = since
			for _, kind := range []string{"budget_refs", "budgets", "policies"} {
				for _, category := range []string{"", " ", "食費", "交通", "対象外"} {
					for _, start := range []string{s.Start, "2032-02-14", "2032-02-15", s.End} {
						for _, end := range []string{s.Start, "2032-02-14", "2032-02-15", s.End} {
							sel, e := s.Select(Query{kind, start, end, category})
							if err := json.NewEncoder(h).Encode([]any{sel, fmt.Sprint(e)}); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "6cedf802b86c5e7b8ed843846c16bc4dd6f11f52b3d3af7cc81bac7b2d6109f9" {
		t.Fatal(got)
	}
}
