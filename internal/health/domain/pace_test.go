package domain

import (
	"testing"
	"time"
)

func TestWeightPace(t *testing.T) {
	for _, tc := range []struct {
		date, next string
		days       int
	}{
		{"2031-01-31", "2031-02-28", 28}, {"2032-01-31", "2032-02-29", 29}, {"2032-12-31", "2033-01-31", 31},
	} {
		at, _ := time.Parse(time.DateOnly, tc.date)
		day := func(i int) string { return at.AddDate(0, 0, i).Format(time.DateOnly) }
		w := map[string]int{day(-7): 60700, day(-4): 60400, day(0): 60000, day(-28): 12345, day(1): 54321}
		p := WeightPace(w, at, 59000)
		if p.Samples != 3 || p.Last != tc.date || p.Next != tc.next || p.NextGrams != 60000-100*tc.days || p.Arrival != day(10) || p.Reason != "" {
			t.Fatal(p)
		}
		if got := WeightPace(w, at, 60000); got.Reason == "" || got.Arrival != "" {
			t.Fatal(got)
		}
		delete(w, tc.date)
		if got := WeightPace(w, at, 59000); got.Reason == "" || got.Next != "" || got.Arrival != "" {
			t.Fatal(got)
		}
	}
}

func TestEffectiveGoal(t *testing.T) {
	goals := map[string]HealthGoal{"2032-01-01": {Aim: 55000}, "2032-02-01": {Aim: 54000}}
	for date, want := range map[string]int{"2031-12-31": 0, "2032-01-01": 55000, "2032-01-31": 55000, "2032-02-01": 54000} {
		if _, g := EffectiveGoal(goals, date); g.Aim != want {
			t.Fatal(date, g)
		}
	}
}
