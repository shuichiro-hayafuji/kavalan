package dayplan

import "testing"

func TestPreferenceWindow(t *testing.T) {
	d := day()
	p := Preferences{Rules: []Preference{
		{"散歩", "2032-02-21", "", Medium},
		{"散歩", "2032-02-29", "2032-03-01", Pause},
		{"打合せ", "2032-01-01", "", Pause},
		{"未指定", "2032-01-01", "", Medium},
	}}
	for _, v := range []struct {
		date string
		want Priority
	}{
		{"2032-02-20", Low}, {"2032-02-21", Medium}, {"2032-02-29", Pause}, {"2032-03-01", Pause}, {"2032-03-02", Medium},
	} {
		d.Date = v.date
		effective, applied, e := p.Apply(d)
		if e != nil || d.Activities[0].Priority != Low || len(applied) > 1 {
			t.Fatal(v, e)
		}
		got := Pause
		if effective.Activities[0].Title == "散歩" {
			got = effective.Activities[0].Priority
		}
		if got != v.want {
			t.Fatal(v, got)
		}
		plan, e := effective.Propose(nil, nil)
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, a := range plan.Decisions {
			if a.ID == "b" {
				found = a.Priority == High && *a.When == *d.Activities[1].Fixed
			}
			if a.ID == "a" && v.want == Pause {
				t.Fatal("pause counted")
			}
		}
		if !found {
			t.Fatal("fixed")
		}
	}
}
func TestPreferenceValidation(t *testing.T) {
	for _, r := range []Preference{
		{"読書", "2032-02-01", "", High}, {"", "2032-02-01", "", Low},
		{"読書", "2032-02-30", "", Low}, {"読書", "2032-02-01", "2032-01-31", Pause},
	} {
		if (Preferences{Rules: []Preference{r}}).Valid() {
			t.Fatal(r)
		}
	}
	d := day()
	d.Activities = d.Activities[:1]
	r := Preference{"散歩", d.Date, d.Date, Pause}
	if _, _, e := (Preferences{Rules: []Preference{r}}).Apply(d); e != ErrPaused {
		t.Fatal(e)
	}
	if (Preferences{Rules: []Preference{r, r}}).Valid() {
		t.Fatal("duplicate")
	}
}
