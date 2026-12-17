package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// e0c7e17 の単日、予算期間、翌期比較の照会結果を固定する。
func TestPolicyWindowParity(t *testing.T) {
	h := sha256.New()
	for _, start := range []string{"2032-02-15", "2032-02-29", "2032-03-14"} {
		for _, common := range []string{"", "通常"} {
			for _, period := range []string{"", "今期"} {
				s := Snapshot{Version: "sample", Start: "2032-02-15", ForecastStart: start, End: "2032-04-14", Anchor: 15,
					Budgets:         []Budget{{ID: "a", Category: "食費", Start: "2032-02-15", End: "2032-03-14", Limit: 60, Spent: 7}, {ID: "b", Category: "食費", Start: "2032-03-15", End: "2032-04-14", Limit: 70}},
					DefaultPolicies: map[string]string{"食費": common}, Policies: map[string]string{"a": period},
					PolicyWindows: []PolicyWindow{{Category: "食費", Start: "2032-02-28", End: "2032-02-29", Pause: true}, {Category: "食費", Start: "2032-03-14", End: "2032-03-15", Text: "指定期間"}}}
				for _, kind := range []string{"policies", "policy_period", "budget_pair"} {
					for _, day := range []string{start, "2032-02-29", "2032-03-01", "2032-03-14", "2032-03-15", "2032-04-14"} {
						for _, category := range []string{"食費", "日用品"} {
							got, e := s.Select(Query{Kind: kind, Start: day, End: day, Category: category})
							if err := json.NewEncoder(h).Encode([]any{got, fmt.Sprint(e)}); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "910758d6e4956f11851b1042b0149f66d9f97ecfed4b7919e3947a1fc1390d90" {
		t.Fatal(got)
	}
}
