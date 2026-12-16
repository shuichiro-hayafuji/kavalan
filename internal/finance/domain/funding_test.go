package domain

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestFundingAcrossBoundary(t *testing.T) {
	r := forecast.Report{
		Days: []forecast.Day{
			{Date: "2032-04-14", Closing: -5, Additional: 5, DebitFirstGap: 9},
			{Date: "2032-04-15", Closing: -7, Additional: 2},
		},
		Periods: []forecast.Period{{Start: "2032-04-14", End: "2032-04-14"}, {Start: "2032-04-15", End: "2032-04-15"}},
	}
	p := Summarize(r, "2032-04-15")
	if p.Total != 7 || p.BeforeAvailable != 5 || len(p.Deadlines) != 2 || p.Deadlines[1].Additional != 2 || p.Periods[1].Cumulative != 7 || len(p.DebitRisks) != 1 || p.DebitRisks[0].Additional != 9 {
		t.Fatal(p)
	}
	if FirstFundingIncrease(p, p) != nil {
		t.Fatal("同じ計算結果で不足額が増えています")
	}
}
