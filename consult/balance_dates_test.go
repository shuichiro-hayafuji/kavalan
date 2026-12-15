package consult

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestBalanceDates(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Opening: 12, Start: "2032-02-10", End: "2032-03-10", Facts: []Fact{
		{"private-income", "給与", "2032-02-13", yen(20), "estimated"},
		{"private-debit", "secret", "2032-02-13", yen(-15), "confirmed"},
		{"private-missing", "secret", "", yen(9999), "unknown"},
		{"later", "給与", "2032-03-03", yen(10), "confirmed"},
		{"private-outside", "secret", "2032-03-05", yen(10), "unknown"},
	}, Budgets: []Budget{
		{ID: "private-budget", Category: "secret", Start: "2032-02-10", End: "2032-02-14", Mode: "dated", Payment: "2032-02-13", Limit: 5},
		{ID: "private-gap", Category: "secret", Start: "2032-02-15", End: "2032-03-10", Mode: "unknown", Limit: 1},
	}}
	before := clone(s)
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	read := func(kind, start, end string) *BalanceDates {
		t.Helper()
		q := Query{Kind: kind, Start: start, End: end}
		r, e := s.Select(q)
		raw, _ := json.Marshal(r)
		if e != nil || r.BalanceDates == nil || r.Version != "v" || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "9999") {
			t.Fatal(e, string(raw))
		}
		source := selectionSource(q, r)
		if source.Title == "" || source.Detail == "" || source.Scope != sourcePeriod(start, end) {
			t.Fatal(source)
		}
		return r.BalanceDates
	}
	m := read("month_ends", "2032-02-29", s.End)
	if !reflect.DeepEqual(m.Ends, o.MonthEnds) || len(m.Ends) != 1 || m.Ends[0].Planned != 12 || m.EstimatedIncome != 1 || m.Unknown != 1 || m.UndatedBudgets != 1 || len(m.Before) > 0 {
		t.Fatal(m)
	}
	p := read("period_ends", s.Start, s.End)
	if !reflect.DeepEqual(p.Ends, o.PeriodEnds) || p.Through != "2032-02-14" || p.UndatedBudgets != 0 {
		t.Fatal(p)
	}
	b := read("before_paydays", s.Start, s.End)
	if !reflect.DeepEqual(b.Before, o.BeforePaydays) || len(b.Before) != 2 || b.Before[0].RequiredRisk != 3 || b.Before[0].PlannedRisk != 8 || !strings.Contains(b.Description("before_paydays"), "予算込み 8円") {
		t.Fatal(b)
	}
	for _, q := range []Query{
		{Kind: "before_paydays", Start: "2032-02-13", End: "2032-02-28"},
		{Kind: "before_paydays", Start: s.Start, End: "2032-02-12"},
		{Kind: "month_ends", Start: "2032-03-01", End: s.End},
	} {
		v := read(q.Kind, q.Start, q.End)
		if v.Through != "" || strings.Contains(v.Description(q.Kind), "0円") || v.Unknown != 0 {
			t.Fatal(v)
		}
	}
	if _, e := s.Select(Query{Kind: "month_ends", Start: s.Start, End: s.End, Category: "secret"}); e == nil {
		t.Fatal("費目指定")
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("照会で変更")
	}
	s.ForecastStart = "2032-02-12"
	if _, e := s.Select(Query{Kind: "period_ends", Start: s.Start, End: s.End}); e == nil {
		t.Fatal("基準日より前")
	}
}
