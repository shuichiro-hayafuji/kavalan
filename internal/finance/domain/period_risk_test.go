package domain

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestCashPeriodSlice(t *testing.T) {
	const a, b, c = "2032-02-13", "2032-02-14", "2032-02-15"
	report := forecast.Report{Periods: []forecast.Period{{Start: a, End: c}}, Days: []forecast.Day{
		{Date: a, Closing: -7, Additional: 7, Cumulative: 7}, {Date: b, Closing: -3, Cumulative: 7, DebitFirstGap: 1}, {Date: c, Closing: -10, Additional: 3, Cumulative: 10},
	}}
	ledger := PeriodLedger{Planned: report, Required: report, Impact: DailyImpacts{b: {RequiredOpening: -7, PlannedOpening: -7}}}
	result, err := ledger.CashPeriods(b, b)
	if err != nil || len(result) != 1 {
		t.Fatal(result, err)
	}
	r := result[0]
	for _, risk := range []CashRisk{r.PlannedRisk, r.RequiredRisk} {
		if risk.Prior != 7 || risk.Additional != 0 || risk.Closing == nil || risk.Closing.Maximum != 3 || risk.Closing.WorstDate != b || risk.DebitFirst == nil || risk.DebitFirst.Maximum != 1 {
			t.Fatal(risk)
		}
	}
}
