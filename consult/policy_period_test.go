package consult

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPolicyPeriodClipped(t *testing.T) {
	s := Snapshot{Version: "one", Start: "2032-02-01", ForecastStart: "2032-02-27", End: "2032-03-31",
		Budgets: []Budget{
			{ID: "a", Category: "食費", Start: "2032-02-01", End: "2032-02-29", Limit: 10, Spent: 3},
			{ID: "b", Category: "食費", Start: "2032-03-01", End: "2032-03-31"},
			{ID: "c", Category: "自由費", Start: "2032-02-01", End: "2032-02-29"}},
		Policies: map[string]string{"a": "通常", "b": "翌期の秘密", "c": "他費目の秘密"},
		PolicyWindows: []PolicyWindow{
			{Category: "食費", Start: "2032-02-10", End: "2032-02-26", Text: "過去の秘密"},
			{Category: "食費", Start: "2032-02-28", End: "2032-03-01", Pause: true},
			{Category: "自由費", Start: "2032-02-27", End: "2032-02-29", Text: "別の秘密"},
		}}
	q := Query{"policy_period", "2032-02-29", "2032-02-29", "食費"}
	r, e := s.Select(q)
	want := []PolicySpan{{Start: "2032-02-27", End: "2032-02-27", Text: "通常"}, {Start: "2032-02-28", End: "2032-02-29", Pause: true}}
	if e != nil || !reflect.DeepEqual(r.PolicySpans, want) || len(r.Budgets) != 1 || r.Remaining["a"] != 7 || r.Policies != nil || r.Start != "2032-02-27" || r.End != "2032-02-29" {
		t.Fatal(r, e)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "秘密") {
		t.Fatal("unrelated policy")
	}
	source := selectionSource(q, r)
	if source.Scope != "食費 ・ 2032-02-27〜2032-02-29" || strings.Contains(source.Detail, "通常") {
		t.Fatal(source)
	}
	q.Kind = "policies"
	r, e = s.Select(q)
	raw, _ = json.Marshal(r)
	if e != nil || len(r.PolicySpans) != 0 || strings.Contains(string(raw), "通常") || strings.Contains(string(raw), "秘密") {
		t.Fatal("single day scope")
	}
	for _, bad := range []Query{
		{"policy_period", s.Start, s.Start, "食費"},
		{"policy_period", s.since(), s.End, "食費"},
		{"policy_period", s.End, s.End, " "},
		{"policies", s.Start, s.Start, "食費"},
	} {
		if _, e := s.Select(bad); e == nil {
			t.Fatal(bad)
		}
	}
	q.Kind = "policy_period"
	q.Category = "食"
	if r, e := s.Select(q); e != nil || len(r.PolicySpans) > 0 || len(r.Budgets) > 0 {
		t.Fatal("partial category", e)
	}
	q.Category = "食費"
	s.Budgets = append(s.Budgets, s.Budgets[0])
	if _, e := s.Select(q); e == nil {
		t.Fatal("ambiguous period")
	}
}
