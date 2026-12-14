package consult

import (
	"reflect"
	"testing"
)

func TestComparisonLaterWithdrawal(t *testing.T) {
	s := fundingFixture()
	s.Budgets[0].Payment = "2032-02-16"
	before := clone(s)
	c, e := s.Compare([]Change{{"home", yen(18)}})
	if e != nil {
		t.Fatal(e)
	}
	a := c.Impact
	if a.Through != s.End || a.EstimatedIncomes != 1 || a.Current != (Coverage{9, "2032-02-16"}) || a.Proposed != (Coverage{4, "2032-03-15"}) {
		t.Fatal(a)
	}
	if !reflect.DeepEqual(a.Payments, []BudgetPayment{{"home", "2032-02-16", false}}) || !reflect.DeepEqual(s, before) {
		t.Fatal(a.Payments)
	}
	for i, p := range c.Current.Forecast.Periods {
		if p.Additional != []int64{0, 4, 5}[i] || c.Proposed.Forecast.Periods[i].Additional != []int64{0, 0, 4}[i] {
			t.Fatal(p)
		}
	}
	if c.Proposed.Forecast.Days[3].Closing != 1 {
		t.Fatal("payment date")
	}
}
func TestComparisonOutsideForecast(t *testing.T) {
	s := fundingFixture()
	s.Budgets[0].Payment = "2032-03-18"
	c, e := s.Compare([]Change{{"home", yen(99)}})
	if e != nil || len(c.Impact.Payments) != 1 || !c.Impact.Payments[0].Outside || c.Impact.Proposed != (Coverage{}) || c.Impact.Current != (Coverage{}) {
		t.Fatal(c.Impact, e)
	}
}
func TestComparisonNoDoubleCounting(t *testing.T) {
	s := fundingFixture()
	c, e := s.Compare([]Change{{"home", yen(13)}})
	if e != nil || c.Impact.Current != (Coverage{10, s.Start}) || c.Impact.Proposed != (Coverage{}) || c.Current.Forecast.Periods[2].MaxGap != 9 || c.Current.Forecast.Periods[2].Additional != 0 {
		t.Fatal(c.Impact, e)
	}
}
