package domain

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestFirstShortages(t *testing.T) {
	const a, b = "2032-02-14", "2032-02-15"
	for _, tc := range []struct{ closing, debit string }{{"", ""}, {a, a}, {b, a}, {a, b}, {"", b}, {b, ""}} {
		r := forecast.Report{Days: []forecast.Day{{Date: a}, {Date: b}}, Periods: []forecast.Period{{Start: a, End: a}, {Start: b, End: b}}}
		for i := range r.Days {
			d := &r.Days[i]
			if tc.closing != "" && d.Date >= tc.closing {
				d.Closing = -1
				if tc.closing == d.Date {
					d.Additional = 1
				}
			}
			if tc.debit != "" && d.Date >= tc.debit {
				d.DebitFirstGap = 2
			}
		}
		plan, alerts := SummarizeWithAlerts(r, b)
		date := func(d *forecast.Day) string {
			if d == nil {
				return ""
			}
			return d.Date
		}
		if date(alerts.FirstClosing) != tc.closing || date(alerts.FirstDebit) != tc.debit {
			t.Fatal(tc, alerts)
		}
		if (len(plan.DebitRisks) == 0) != (tc.debit == "") || (len(plan.Deadlines) == 0) != (tc.closing == "") {
			t.Fatal(plan)
		}
		if len(plan.DebitRisks) > 0 && plan.DebitRisks[0].Date != tc.debit || len(plan.Deadlines) > 0 && plan.Deadlines[0].Date != tc.closing {
			t.Fatal(plan)
		}
	}
}
