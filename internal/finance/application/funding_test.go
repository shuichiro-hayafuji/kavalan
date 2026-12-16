package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestEarlierDeadline(t *testing.T) {
	const start, end = "2032-04-14", "2032-04-15"
	amount := int64(-10)
	calculate := func(day string) forecast.Report {
		r, err := forecast.Project(start, end, 15, 0, []forecast.Event{{ID: "payment", Date: day, Yen: &amount}}, true)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b, change := CompareFunding(calculate(end), calculate(start), end)
	if a.Total != b.Total || a.BeforeAvailable != 0 || b.BeforeAvailable != 10 || change == nil || change.Date != start || change.Extra != 10 {
		t.Fatal(a, b, change)
	}
}
