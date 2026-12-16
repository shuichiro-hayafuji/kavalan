package forecast

import (
	"math"
	"reflect"
	"testing"
)

func yen(n int64) *int64 { return &n }

func TestCarryAcrossPeriods(t *testing.T) {
	events := []Event{
		{"a", "2032-02-13", yen(-150), false},
		{"b", "2032-02-16", yen(-40), false},
		{"c", "2032-02-17", yen(200), false},
		{"d", "2032-02-29", yen(-180), false},
	}
	r, err := Project("2032-02-13", "2032-03-15", 15, 100, events, true)
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range r.Days {
		wantTotal := int64(50)
		if i >= 3 {
			wantTotal = 90
		}
		if d.Cumulative != wantTotal {
			t.Fatal(d)
		}
	}
	want := []Period{
		{"2032-02-13", "2032-02-14", "2032-02-13", "2032-02-13", 50, 50},
		{"2032-02-15", "2032-03-14", "2032-02-15", "2032-02-16", 90, 40},
		{Start: "2032-03-15", End: "2032-03-15", FirstGap: "2032-03-15", WorstDate: "2032-03-15", MaxGap: 70},
	}
	if !reflect.DeepEqual(r.Periods, want) || len(r.Days) != 32 || r.Days[3].Additional != 40 || r.Days[16].Additional != 0 || r.Days[31].Closing != -70 {
		t.Fatalf("%+v", r)
	}
}

func TestOrderAndUnknowns(t *testing.T) {
	const date = "2030-01-01"
	a := Event{"a", date, yen(100), false}
	b := Event{"b", date, yen(-80), false}
	for _, items := range [][]Event{{a, b}, {b, a}} {
		items = append(items, Event{"c", "", yen(200), false}, Event{"d", date, nil, false}, Event{"e", "2030-01-02", yen(-300), false})
		r, err := Project(date, date, 1, 20, items, true)
		if err != nil || r.Days[0] != (Day{Date: date, Closing: 40, DebitFirstGap: 60}) || r.Periods[0].FirstGap != "" || len(r.Excluded) != 3 {
			t.Fatalf("%+v %v", r, err)
		}
	}
}

func TestBudgetAndPostponement(t *testing.T) {
	items := []Event{{"card", "2030-12-31", yen(-90), false}, {"food", "2030-12-31", yen(-20), true}, {"unknown", "", yen(30), false}}
	run := func(use bool) Report {
		r, err := Project("2030-12-31", "2031-01-01", 1, 100, items, use)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	base := run(false)
	proposal := run(true)
	if base.Days[0].Closing != 10 || proposal.Days[0].Additional != 10 || !reflect.DeepEqual(base, run(false)) {
		t.Fatal(base, proposal)
	}
	items[0].Date = "2031-01-01"
	shifted := run(true)
	if shifted.Days[0].Closing != 80 || shifted.Days[1].Additional != 10 || shifted.Periods[0].FirstGap != "" {
		t.Fatal(shifted)
	}
}

func TestInvalid(t *testing.T) {
	const d = "2030-01-01"
	a := Event{"a", d, yen(1), false}
	for _, events := range [][]Event{{a, a}, {{"", "", nil, false}}, {{"b", "2030-02-30", nil, false}}, {{"b", d, yen(math.MaxInt64), false}, a}, {{"c", d, yen(math.MinInt64), false}}} {
		if _, err := Project(d, d, 15, 0, events, false); err == nil {
			t.Fatal(events)
		}
	}
	if _, err := Project(d, d, 31, 0, nil, true); err == nil {
		t.Fatal("anchor")
	}
	if _, err := Project(d, d, 15, math.MaxInt64, []Event{a}, true); err == nil {
		t.Fatal("overflow")
	}
}

func TestDebitOverflow(t *testing.T) {
	const date = "2030-01-01"
	if _, err := Project(date, date, 1, -math.MaxInt64, []Event{{"a", date, yen(-1), false}}, false); err == nil {
		t.Fatal("negative overflow")
	}
}

func TestHoldAfterIncome(t *testing.T) {
	const d = "2032-02-15"
	events := []Event{{"salary", d, yen(70), false}, {"bill", d, yen(-15), false}}
	plan, e := ProjectWithHolds(d, d, 15, 10, events, []Hold{{d, 30}, {d, 40}})
	if e != nil || plan.Days[0].Closing != -5 || plan.Days[0].DebitFirstGap != 5 || plan.Days[0].Additional != 5 {
		t.Fatal(e, plan)
	}
	for _, bad := range [][]Hold{{{d, -1}}, {{"2032-02-14", 3}}, {{d, math.MaxInt64}, {d, 1}}} {
		if _, e = ProjectWithHolds(d, d, 15, 10, events, bad); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestCombinedBudgetRange(t *testing.T) {
	const date = "2032-03-15"
	events := []Event{{"spend", date, yen(-math.MaxInt64 + 1), true}}
	project := func(held int64) (Report, error) {
		return ProjectWithHolds(date, date, 15, math.MaxInt64, events, []Hold{{date, held}})
	}
	if r, err := project(1); err != nil || r.Days[0].Closing != 0 {
		t.Fatal("limit", err)
	}
	for _, n := range []int64{2, 3} {
		if _, err := project(n); err == nil {
			t.Errorf("combined daily budget exceeds range with hold %d", n)
		}
	}
	// 予定済みの支出は予算の合計に含めない。
	events[0].Budget = false
	if r, err := project(3); err != nil || r.Days[0].Closing != -2 {
		t.Fatal("required expense", err)
	}
}
