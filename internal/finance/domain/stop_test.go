package domain

import (
	"math"
	"testing"
)

func TestPaymentsAfterStop(t *testing.T) {
	const cutoff = "2031-12-31"
	const due = "2032-01-12"
	const end = "2032-03-31"
	targets, missing, err := StopTargets([]Series{{Category: "動画", Yen: -10}}, []string{"動画"})
	if err != nil || missing != 0 {
		t.Fatal(missing, err)
	}
	line := func(key, use string, n int64) BillAllocation {
		return BillAllocation{Occurrence: Occurrence{Key: key, Category: "動画", Use: use, Payment: due, Yen: n}, Remaining: n}
	}
	fact := func(n int64, included bool) SourcedFact {
		return SourcedFact{Fact: Fact{Date: due, Category: "動画", Confidence: "estimated", Yen: &n}, Included: included}
	}
	lines := []BillAllocation{line("a", cutoff, -7), line("b", "2032-01-01", -10)}
	bills := []Bill{{Payment: due, Card: "c", Included: map[string]int64{"a": 3}}}
	facts := map[string]SourcedFact{"series/a": fact(-7, false), "series/b": fact(-10, false), "bill/c/2032-01": fact(-3, false)}
	check := func(retained int64, save bool) {
		t.Helper()
		p, e := targets.PaymentsAfterStop(cutoff, end, lines, bills, facts)
		if e != nil || p.RetainedYen != retained || p.Omit["fact/series/a"] || p.Omit["fact/series/b"] != save || (p.FirstSaving == due) != save {
			t.Fatal(p, e)
		}
	}
	check(10, true)
	facts["bill/c/2032-01"] = fact(-3, true)
	check(7, true)
	facts["series/b"] = fact(-10, true)
	check(7, false)
	facts["series/b"] = fact(-10, false)
	lines[1].Review = true
	check(7, false)
	facts["bill/c/2032-01"] = fact(-3, false)
	lines[0] = line("a", cutoff, -math.MaxInt64)
	facts["series/a"] = fact(-math.MaxInt64, false)
	if _, e := targets.PaymentsAfterStop(cutoff, end, lines, bills, facts); e != ErrSchedule {
		t.Fatal(e)
	}
}
