package domain

import (
	"math"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestPeriodGrossAmounts(t *testing.T) {
	const a, b = "2032-02-14", "2032-02-15"
	report := forecast.Report{Periods: []forecast.Period{{Start: a, End: b}}, Days: []forecast.Day{{Date: a}, {Date: b}}}
	ledger := PeriodLedger{Planned: report, Required: report, Impact: DailyImpacts{a: {}}}
	for _, day := range []string{b, a} {
		for _, n := range []int64{math.MaxInt64, -math.MaxInt64} {
			ledger.Entries = append(ledger.Entries, PeriodEntry{Date: day, Yen: n, Category: "非公開", Confidence: "estimated"})
		}
	}
	owners, err := ledger.Balances(a, b, true)
	if err != nil {
		t.Fatal(err)
	}
	owner := owners[a]
	summaries, err := ledger.Balances(a, b, false)
	if err != nil {
		t.Fatal(err)
	}
	summary := summaries[a]
	if len(summary.Sources) != 0 || owner.PeriodAmounts != summary.PeriodAmounts || summary.Income != "18446744073709551614" || summary.EstimatedExpense != "-18446744073709551614" {
		t.Fatal(summary)
	}
	if len(owner.Sources) != 2 || owner.Sources[0].Kind != "income" || owner.Sources[1].Kind != "expense" || owner.Sources[0].Lines[0].Date != a {
		t.Fatal(owner)
	}
	ledger.Required.Days = ledger.Required.Days[:1]
	if _, err = ledger.Balances(a, b, false); err == nil {
		t.Fatal("期末の残高が欠落")
	}
}
