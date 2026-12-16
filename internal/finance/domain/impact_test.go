package domain

import (
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestImpactPeriods(t *testing.T) {
	a := forecast.Report{Days: []forecast.Day{{Date: "2032-02-14", Additional: 4}, {Date: "2032-02-15", Additional: 1}}, Periods: []forecast.Period{{Start: "2032-02-14", End: "2032-02-15"}}}
	b := forecast.Report{Days: []forecast.Day{{Date: "2032-02-14"}, {Date: "2032-02-15", Additional: 7, DebitFirstGap: 9, Closing: -7}}, Periods: a.Periods}
	before := append([]forecast.Day(nil), b.Days...)
	p := ComparePostponement(a, b, "2032-02-15", 2, false)
	if p.WithoutFee == nil || p.WithoutFee.Total != 5 || p.DebitFirstGap != 9 || len(p.Relief) != 1 || p.Relief[0].Ends != "2032-02-15" || p.FirstIncrease.Extra != 2 {
		t.Fatal(p)
	}
	if got := ComparePostponement(a, b, "2032-02-15", 2, true); got.WithoutFee != nil || got.FirstIncrease != nil || got.Relief != nil {
		t.Fatal(got)
	}
	result, e := CompareIncome(a, b, Summarize(a, ""))
	if e != nil || result.FirstExtra.Without != 7 || result.FirstDebit.Without != 9 || !reflect.DeepEqual(before, b.Days) {
		t.Fatal(e, result)
	}
	for _, bad := range []forecast.Report{{}, {Days: []forecast.Day{{Date: "2032-02-13"}, {Date: "2032-02-14"}}}} {
		if _, e := CompareIncome(bad, b, FundingPlan{}); e != ErrChange {
			t.Fatal("different period")
		}
	}
}
