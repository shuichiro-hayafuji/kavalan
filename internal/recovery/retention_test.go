package recovery

import (
	"testing"
	"time"
)

func TestCoverageGaps(t *testing.T) {
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	const day = 24 * time.Hour
	point := func(age, delay time.Duration) Point {
		at := now.Add(-age)
		return Point{Captured: at, Completed: at.Add(delay), Dump: Digest{1}, Inventory: Inventory{Rows: Digest{2}, Photos: map[string]Digest{}}}
	}
	check := func(want time.Duration, points ...Point) {
		t.Helper()
		if got, err := CoverageGaps(now, 2*day, points); err != nil || got.BeforeFirst+got.AfterFirst != want {
			t.Fatal(got, err, want)
		}
	}
	for _, tc := range []struct {
		points []Point
		want   Gaps
	}{
		{nil, Gaps{BeforeFirst: 7 * day}},
		{[]Point{point(day/2, 0), point(3*day, 0)}, Gaps{BeforeFirst: 4 * day, AfterFirst: day + day/2}},
		{[]Point{point(9*day, 0)}, Gaps{AfterFirst: 7 * day}},
		{[]Point{point(3*day, day+time.Hour)}, Gaps{BeforeFirst: 5*day + time.Hour, AfterFirst: 2*day - time.Hour}},
	} {
		if got, err := CoverageGaps(now, 7*day, tc.points); err != nil || got != tc.want {
			t.Fatal(got, err, tc.want)
		}
	}
	check(2 * day)
	check(0, point(day, 0), point(2*day, 0))
	check(time.Nanosecond, point(day, time.Nanosecond), point(2*day, 0))
	check(2*day, point(2*day, day+time.Second))
	check(day, point(day/2, 0), point(day/2, 0), point(2*day+day/2, 0))
	check(time.Minute, point(day, time.Minute), point(2*day, 0), point(2*day+time.Hour, time.Hour))
	if _, err := CoverageGaps(now, day, []Point{point(0, time.Second)}); err != ErrIncomplete {
		t.Fatal(err)
	}
}
