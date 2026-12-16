package consult

import (
	"reflect"
	"testing"
)

func TestIncomeComparison(t *testing.T) {
	s := fixture()
	s.Opening = 20
	s.Facts = []Fact{
		{"one", "見込み", s.Start, yen(12), "estimated"},
		{"two", "見込み", s.End, yen(30), "estimated"},
		{"confirmed", "入金", s.Start, yen(10), "confirmed"},
		{"bill", "支出", s.End, yen(-40), "estimated"},
		{"skip", "不明", "", yen(20), "unknown"},
		{"paired", "照合済み", s.Start, yen(10), "estimated"},
		{"past", "過去", "2032-02-12", yen(50), "estimated"},
	}
	s.linked = map[string]string{"paired": "confirmed"}
	s.Budgets = []Budget{{ID: "daily", Category: "食費", Start: s.Start, End: s.End, Mode: "daily", Limit: 12}}
	initial := clone(s)
	v, err := s.Cashflow()
	if err != nil || v.WithoutIncome == nil {
		t.Fatal(err)
	}
	c := v.WithoutIncome
	if c.Count != 2 || c.Required.FirstExtra == nil || *c.Required.FirstExtra != (IncomeDifference{Date: s.End, Current: 0, Without: 10}) || c.Planned.FirstExtra == nil || *c.Planned.FirstExtra != (IncomeDifference{Date: s.End, Current: 0, Without: 22}) {
		t.Fatal(c)
	}
	r, err := s.Funding(FundingRequest{Version: s.Version, ExcludeEstimatedIncome: true})
	if err != nil || r.ExcludedCount != c.Count || r.Proposed.Total != c.Planned.Total || !reflect.DeepEqual(r.Proposed.Periods, c.Planned.Periods) || !reflect.DeepEqual(r.Proposed.Deadlines, c.Planned.Deadlines) || v.PlannedFunding.Total != 0 || !reflect.DeepEqual(initial, s) {
		t.Fatal(r, err)
	}
}

func TestIncomeComparisonPriorShortfall(t *testing.T) {
	s := fixture()
	s.Budgets = nil
	s.Opening = 0
	s.Facts = []Fact{{"first", "固定費", s.Start, yen(-20), "confirmed"}, {"pay", "入金", "2032-02-14", yen(25), "estimated"}, {"last", "支出", s.End, yen(-10), "confirmed"}}
	v, e := s.Cashflow()
	if e != nil || v.WithoutIncome == nil {
		t.Fatal(e)
	}
	a := v.WithoutIncome.Planned
	if a.FirstExtra == nil || *a.FirstExtra != (IncomeDifference{Date: s.End, Current: 20, Without: 30}) || a.Total != 30 || a.CurrentTotal != 20 {
		t.Fatal(a)
	}
	s.Facts[1].Confidence = "confirmed"
	v, e = s.Cashflow()
	if e != nil || v.WithoutIncome != nil {
		t.Fatal(e, v.WithoutIncome)
	}
}

func TestIncomeComparisonDebitOnly(t *testing.T) {
	s := fixture()
	s.Budgets = nil
	s.Opening = 0
	s.Facts = []Fact{{"pay", "入金", s.Start, yen(25), "estimated"}, {"debit", "支出", s.End, yen(-10), "confirmed"}, {"credit", "返金", s.End, yen(10), "confirmed"}}
	v, e := s.Cashflow()
	if e != nil || v.WithoutIncome == nil {
		t.Fatal(e)
	}
	a := v.WithoutIncome.Required
	if a.FirstExtra != nil || a.FirstDebit == nil || *a.FirstDebit != (IncomeDifference{Date: s.End, Current: 0, Without: 10}) || a.Total != 0 {
		t.Fatal(a)
	}
}
