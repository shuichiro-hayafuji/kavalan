package consult

import (
	"math"
	"reflect"
	"testing"
)

func TestAwaitingExpenses(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts,
		Fact{"later", "後", s.End, yen(-25), "unknown"},
		Fact{"before", "先", s.Start, yen(-50), "unknown"},
		Fact{"same", "同日", s.Start, yen(20), "estimated"},
		Fact{"income", "未確認入金", s.Start, yen(100), "unknown"},
		Fact{"undated", "未定", "", yen(-150), "unknown"},
		Fact{"past", "期間外", "2032-02-12", yen(-180), "unknown"})
	original := clone(s)
	o, e := s.Cashflow()
	if e != nil || o.AwaitingUnavailable || o.AwaitingExpenses == nil {
		t.Fatal(e, o.AwaitingUnavailable)
	}
	a := o.AwaitingExpenses
	if a.Amount != 75 || a.Count != 2 || a.Items[0].Category != "先" || a.Required.First != s.End || a.Required.Total != 15 || a.Required.FirstDebit == nil || a.Required.FirstDebit.Without != 10 || a.Planned.First != "2032-02-14" || a.Planned.Total != 70 || a.Planned.CurrentTotal != 0 || o.PlannedFunding.Total != 0 || o.WithoutIncome.Planned.Total != 15 || !reflect.DeepEqual(s, original) {
		t.Fatal(a, o.WithoutIncome)
	}
	for _, i := range []int{3, 4} {
		s.Facts[i].Confidence = "estimated"
	}
	explicit, e := s.Cashflow()
	if e != nil || explicit.AwaitingExpenses != nil || !reflect.DeepEqual(explicit.PlannedFunding.Deadlines, a.Planned.Deadlines) || !reflect.DeepEqual(explicit.RequiredFunding.Periods, a.Required.Periods) {
		t.Fatal(e, explicit.PlannedFunding)
	}
	s.Facts[3].Confidence = "unknown"
	s.Facts[3].Yen = yen(math.MinInt64)
	safe, e := s.Cashflow()
	if e != nil || safe.AwaitingExpenses != nil || !safe.AwaitingUnavailable || safe.Required.Days[3].Closing != 10 {
		t.Fatal(e, safe.AwaitingUnavailable)
	}
}
