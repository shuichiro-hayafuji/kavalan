package consult

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestBalanceDates(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Opening: 12, Start: "2032-02-10", End: "2032-03-10", Facts: []Fact{
		{ID: "private-income", Category: "給与", Date: "2032-02-13", Yen: yen(20), Confidence: "estimated"},
		{ID: "private-debit", Category: "secret", Date: "2032-02-13", Yen: yen(-15), Confidence: "confirmed"},
		{ID: "private-missing", Category: "secret", Date: "", Yen: yen(9999), Confidence: "unknown"},
		{ID: "later", Category: "給与", Date: "2032-03-03", Yen: yen(10), Confidence: "confirmed"},
		{ID: "private-outside", Category: "secret", Date: "2032-03-05", Yen: yen(10), Confidence: "unknown"},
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

func TestPeriodCash(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"private-budget", "secret", s.Start, "2032-02-15", 11, 1, "daily", ""}, Budget{"unknown", "secret", s.Start, s.End, 25, 0, "unknown", ""})
	s.Facts = append(s.Facts, Fact{ID: "private", Category: "secret", Date: "2032-02-15", Yen: yen(-3), Confidence: "estimated"}, Fact{ID: "pending", Category: "secret", Date: "2032-02-14", Yen: yen(9999), Confidence: "unknown"}, Fact{ID: "future", Category: "secret", Date: "2032-03-10", Yen: yen(8888), Confidence: "confirmed"})
	before := clone(s)
	q := Query{Kind: "period_cash", Start: "2032-02-14", End: "2032-02-15"}
	r, e := s.Select(q)
	if e != nil || r.BalanceDates == nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(r)
	for _, word := range []string{"Sources", "Lines", "private", "secret", "9999", "8888", "日用品", "給与"} {
		if strings.Contains(string(raw), word) {
			t.Fatal(word, string(raw))
		}
	}
	v := r.BalanceDates
	if len(v.Cash) != 2 || v.Through != q.End || v.Unknown != 1 || v.UndatedBudgets != 1 || v.EstimatedIncome != 1 {
		t.Fatal(v)
	}
	a, b := v.Cash[0], v.Cash[1]
	if a.Start != q.Start || a.End != q.Start || a.RequiredOpening != "10" || a.PlannedOpening != "-14" || a.Allocation != "-3" || a.PlannedClosing != "-17" || b.Start != q.End || b.End != q.End || b.PlannedOpening != a.PlannedClosing || b.Income != "6" || b.EstimatedIncome != "6" || b.EstimatedExpense != "-3" || b.Expense != "-3" || b.RequiredClosing != "13" || b.PlannedClosing != "-17" {
		t.Fatal(a, b)
	}
	src := selectionSource(q, r)
	if !strings.Contains(src.Detail, "支払日未定の予算1件") || !strings.Contains(src.Detail, "未確認の入出金") || src.Scope != sourcePeriod(q.Start, q.End) {
		t.Fatal(src)
	}
	if !reflect.DeepEqual(s, before) {
		t.Fatal("変更あり")
	}
	q.Category = "secret"
	if _, e := s.Select(q); e == nil {
		t.Fatal("費目指定")
	}
	s.ForecastStart = "2032-02-15"
	q.Category = ""
	if _, e := s.Select(q); e == nil {
		t.Fatal("基準日前")
	}
}

func TestPeriodCashMatchesOverview(t *testing.T) {
	rebased := evidenceFixture(t)
	rebased.ForecastStart = "2032-02-14"
	rebased.AsOf = "2032-02-14T10:00:00+09:00"
	for _, s := range []Snapshot{fundingFixture(), mealBillFixture(t), splitInvoiceFixture(t), rebased} {
		o, e := s.Cashflow()
		if e != nil {
			t.Fatal(e)
		}
		r, e := s.Select(Query{Kind: "period_cash", Start: s.since(), End: s.End})
		if e != nil || r.BalanceDates == nil || len(r.BalanceDates.Cash) != len(o.PeriodBalances) {
			t.Fatal(e, r)
		}
		for _, row := range r.BalanceDates.Cash {
			if row.PeriodAmounts != o.PeriodBalances[row.Start].PeriodAmounts {
				t.Fatal(row, o.PeriodBalances[row.Start])
			}
		}
	}
}

func TestBalanceUncertaintyThroughCutoff(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-01", End: "2032-04-30", Anchor: 15, Opening: 20,
		Facts: []Fact{
			{ID: "prior", Category: "非公開", Date: "2032-03-02", Yen: yen(-9), Confidence: "estimated"},
			{ID: "matched", Category: "非公開", Date: "2032-03-02", Yen: yen(-9), Confidence: "estimated"},
			{ID: "debit", Category: "非公開", Date: "2032-03-03", Yen: yen(-76543), Confidence: "unknown"},
			{ID: "income", Category: "非公開", Date: "", Yen: yen(65432), Confidence: "unknown"},
			{ID: "missing", Category: "非公開", Date: "", Yen: nil, Confidence: "unknown"},
			{ID: "zero", Category: "非公開", Date: "2032-03-31", Yen: yen(0), Confidence: "unknown"},
			{ID: "later", Category: "非公開", Date: "2032-04-01", Yen: yen(-123), Confidence: "estimated"},
			{ID: "after", Category: "非公開", Date: "2032-04-01", Yen: nil, Confidence: "unknown"},
			{ID: "old", Category: "非公開", Date: "2032-02-29", Yen: nil, Confidence: "unknown"},
		}, linked: map[string]string{"matched": "prior"}}
	for _, kind := range []string{"period_cash", "month_ends"} {
		r, err := s.Select(Query{Kind: kind, Start: "2032-03-31", End: "2032-03-31"})
		if err != nil {
			t.Fatal(err)
		}
		v := r.BalanceDates
		want := RoomUnknown{Income: 1, Debit: 1, MissingAmount: 1, Zero: 1, Undated: 2}
		if v.EstimatedExpense != 1 || v.Unknown != 4 || v.UnknownBreakdown != want {
			t.Fatal(v)
		}
		raw, _ := json.Marshal(r)
		for _, word := range []string{"非公開", "76543", "65432", "matched"} {
			if strings.Contains(string(raw), word) {
				t.Fatal(word)
			}
		}
		for _, text := range []string{v.Description(kind), v.RiskSummary()} {
			for _, part := range []string{"見込み出金1件", "未確認の入出金4件", "出金1件", "金額不明1件", "うち日付未定2件", "暫定"} {
				if !strings.Contains(text, part) {
					t.Fatal(part, text)
				}
			}
		}
	}
}
