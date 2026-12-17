package domain

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestDailyImpacts(t *testing.T) {
	rows := DailyImpacts{}
	const day = "2032-02-15"
	debit, income := int64(-3), int64(5)
	rows.Record(day, &income, false, false)
	rows.Record(day, &debit, false, false)
	rows.Record(day, &debit, true, false)
	rows.Record(day, &income, false, true)
	rows.Record(day, nil, false, false)
	base := []forecast.Day{{Date: "2032-02-14", Closing: -2, Additional: 2}, {Date: day, Closing: 0}}
	planned := []forecast.Day{{Date: "2032-02-14", Closing: -4, Additional: 4}, {Date: day, Closing: -5}}
	bad := append([]forecast.Day(nil), planned...)
	bad[1].Date = "2032-02-16"
	if rows.Complete(0, base, bad) == nil || len(rows) != 1 {
		t.Fatal(rows)
	}
	if err := rows.Complete(0, base, planned); err != nil {
		t.Fatal(err)
	}
	if rows[day] != (DailyImpact{RequiredOpening: -2, PlannedOpening: -4, Income: 5, Expense: -3, Allocation: -3, BeforeAllocation: -2, RequiredPrior: 2, PlannedPrior: 4}) {
		t.Fatal(rows)
	}
}
