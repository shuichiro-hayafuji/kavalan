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

func TestPreviewWithoutIncome(t *testing.T) {
	s := fundingFixture()
	s.Budgets[0].Payment = "2032-02-16"
	s.Facts[1].Confidence = "estimated"
	s.Facts = append(s.Facts, Fact{ID: "bonus", Category: "賞与", Date: "2032-02-14", Yen: yen(2), Confidence: "confirmed"})
	before := clone(s)
	c, err := s.Compare([]Change{{"home", yen(18)}})
	if err != nil {
		t.Fatal(err)
	}
	want := CoveragePair{Coverage{13, "2032-02-16"}, Coverage{8, "2032-02-16"}}
	if alt := c.Impact.WithoutIncome; alt == nil || *alt != want || c.Impact.Proposed != (Coverage{2, "2032-03-15"}) || !reflect.DeepEqual(before, s) {
		t.Fatal(alt, c.Impact)
	}
	s.Facts[0].Confidence = "confirmed"
	c, err = s.Compare([]Change{{"home", yen(18)}})
	if err != nil || c.Impact.WithoutIncome != nil {
		t.Fatal(c.Impact, err)
	}
}

func TestDailyPreviewWithoutIncome(t *testing.T) {
	s := fundingFixture()
	s.Budgets[0].Mode = "daily"
	s.Budgets[0].Payment = ""
	p, err := s.dailyPreview(DailyPreview{s.Version, "home", yen(4), ""})
	if err != nil {
		t.Fatal(err)
	}
	if alt := p.Result.Impact.WithoutIncome; alt == nil || alt.Current != (Coverage{15, "2032-02-14"}) || alt.Proposed != (Coverage{3, "2032-03-15"}) || p.Result.Impact.Proposed != (Coverage{}) {
		t.Fatal(alt, p.Result.Impact)
	}
}

func TestBudgetDeadlinesKeepFood(t *testing.T) {
	s := fundingFixture()
	s.Facts[0].Yen = yen(100)
	s.Budgets = append(s.Budgets, Budget{"social", "交際費", s.Start, "2032-02-14", 8, 0, "dated", "2032-02-14"}, Budget{"food", "食費", s.Start, "2032-02-14", 6, 0, "daily", ""})
	original := clone(s)
	c, err := s.Compare([]Change{{"home", yen(26)}, {"social", yen(5)}})
	if err != nil {
		t.Fatal(err)
	}
	want := FundingIncrease{Date: s.Start, Current: 13, Proposed: 16, Extra: 3}
	if c.Impact.Current != c.Impact.Proposed || c.Impact.Current.Total != 24 || c.Impact.FirstIncrease == nil || *c.Impact.FirstIncrease != want || c.Impact.FirstIncreaseWithoutIncome == nil || *c.Impact.FirstIncreaseWithoutIncome != want {
		t.Fatal(c.Impact, c.Impact.FirstIncrease)
	}
	if c.Impact.WithoutIncome.Current.Total != 29 || c.Impact.WithoutIncome.Proposed.Total != 29 || len(c.Differences) != 2 || !reflect.DeepEqual(s, original) {
		t.Fatal(c.Impact)
	}
	// 後半で必要額が追い付いても、変更前より多くは必要にならない。
	reverse, err := s.Compare([]Change{{"home", yen(20)}, {"social", yen(11)}})
	if err != nil || reverse.Impact.FirstIncrease != nil || reverse.Impact.FirstIncreaseWithoutIncome != nil {
		t.Fatal(reverse.Impact, err)
	}
}

func TestFirstIncreaseUsesCumulative(t *testing.T) {
	a := FundingPlan{Deadlines: []Deadline{{Date: "2032-02-14", Additional: 5, Cumulative: 5}, {Date: "2032-03-02", Additional: 3, Cumulative: 8}, {Date: "2032-03-10", Additional: 5, Cumulative: 13}}}
	b := FundingPlan{Deadlines: []Deadline{{Date: "2032-02-14", Additional: 3, Cumulative: 3}, {Date: "2032-03-02", Additional: 5, Cumulative: 8}, {Date: "2032-03-06", Additional: 2, Cumulative: 10}, {Date: "2032-03-10", Additional: 3, Cumulative: 13}}}
	if x := firstFundingIncrease(a, b); x == nil || *x != (FundingIncrease{Date: "2032-03-06", Current: 8, Proposed: 10, Extra: 2}) {
		t.Fatal(x)
	}
	if x := firstFundingIncrease(a, a); x != nil {
		t.Fatal(x)
	}
}
