package consult

import (
	"reflect"
	"testing"
)

func TestIncomeComparison(t *testing.T) {
	s := fixture()
	s.Opening = 20
	s.Facts = []Fact{
		{ID: "one", Category: "見込み", Date: s.Start, Yen: yen(12), Confidence: "estimated"},
		{ID: "two", Category: "見込み", Date: s.End, Yen: yen(30), Confidence: "estimated"},
		{ID: "confirmed", Category: "入金", Date: s.Start, Yen: yen(10), Confidence: "confirmed"},
		{ID: "bill", Category: "支出", Date: s.End, Yen: yen(-40), Confidence: "estimated"},
		{ID: "skip", Category: "不明", Date: "", Yen: yen(20), Confidence: "unknown"},
		{ID: "paired", Category: "照合済み", Date: s.Start, Yen: yen(10), Confidence: "estimated"},
		{ID: "past", Category: "過去", Date: "2032-02-12", Yen: yen(50), Confidence: "estimated"},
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
	s.Facts = []Fact{{ID: "first", Category: "固定費", Date: s.Start, Yen: yen(-20), Confidence: "confirmed"}, {ID: "pay", Category: "入金", Date: "2032-02-14", Yen: yen(25), Confidence: "estimated"}, {ID: "last", Category: "支出", Date: s.End, Yen: yen(-10), Confidence: "confirmed"}}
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
	s.Facts = []Fact{{ID: "pay", Category: "入金", Date: s.Start, Yen: yen(25), Confidence: "estimated"}, {ID: "debit", Category: "支出", Date: s.End, Yen: yen(-10), Confidence: "confirmed"}, {ID: "credit", Category: "返金", Date: s.End, Yen: yen(10), Confidence: "confirmed"}}
	v, e := s.Cashflow()
	if e != nil || v.WithoutIncome == nil {
		t.Fatal(e)
	}
	a := v.WithoutIncome.Required
	if a.FirstExtra != nil || a.FirstDebit == nil || *a.FirstDebit != (IncomeDifference{Date: s.End, Current: 0, Without: 10}) || a.Total != 0 {
		t.Fatal(a)
	}
}
