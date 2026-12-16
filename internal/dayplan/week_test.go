package dayplan

import "testing"

func TestWeeklyBounds(t *testing.T) {
	v := WeekInput{Start: "2032-03-22", Title: "学習", Desired: 5, Minutes: 30, Free: 150, WeekendMorning: 90}
	booked := map[string][]string{"2032-03-22": {"学習", "打合せ"}}
	p := Preferences{Rules: []Preference{{"学習", "2032-03-23", "2032-03-24", Pause}}}
	c := Choices{Rules: map[string]WeekRule{}}
	a, e := v.Recommend(p, c, booked, nil)
	if e != nil || a.Existing != 1 || a.Other != 1 || a.Paused != 2 || a.Suggested != 4 {
		t.Fatal(a, e)
	}
	r := WeekRule{From: v.Start, Reason: "午前", Limit: 6, Window: "avoid"}
	c.Rules[v.Title] = r
	a, e = v.Recommend(p, c, booked, nil)
	if e != nil || a.Suggested != 2 || a.Available != 60 {
		t.Fatal(a, e)
	}
	r.Window = "only"
	c.Rules[v.Title] = r
	a, e = v.Recommend(p, c, booked, nil)
	if e != nil || a.Suggested != 2 || a.Available != 90 {
		t.Fatal(a, e)
	}
	r.Through = "2032-03-25"
	c.Rules[v.Title] = r
	a, e = v.Recommend(p, c, booked, nil)
	if e != nil || a.Missing == "" || a.Maximum != 0 {
		t.Fatal(a, e)
	}
	v.Start = "2032-03-29"
	a, e = v.Recommend(p, c, nil, nil)
	if e != nil || a.Rule != nil || a.Suggested != 5 {
		t.Fatal(a, e)
	}
	v.Category = "費目"
	v.Cost = 20
	a, e = v.Recommend(p, c, nil, func(d string) map[string]int64 {
		if d < "2032-04-01" {
			return map[string]int64{"費目": 30}
		}
		return map[string]int64{"費目": 120}
	})
	if e != nil || a.Suggested != 1 || *a.Remaining != 30 {
		t.Fatal(a, e)
	}
	a, e = v.Recommend(p, c, nil, func(string) map[string]int64 { return nil })
	if e != nil || a.Suggested != 0 || a.Missing == "" {
		t.Fatal(a, e)
	}
}
