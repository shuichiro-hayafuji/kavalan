package dayplan

import "testing"

func day() Day {
	return Day{"2032-02-29", []Slot{{480, 600}, {720, 750}}, []Activity{
		{ID: "a", Title: "散歩", Priority: Low, Minutes: 30},
		{ID: "b", Title: "打合せ", Priority: High, Fixed: &Slot{510, 540}},
		{ID: "c", Title: "読書", Priority: Medium},
		{ID: "d", Title: "学習", Priority: Medium, Minutes: 60, Due: "2032-03-01"},
		{ID: "e", Title: "運動", Priority: Low, Optional: true, Minutes: 60},
	}}
}
func TestPropose(t *testing.T) {
	d := day()
	p, err := d.Propose(nil, nil)
	if err != nil || len(p.Decisions) != 4 || len(p.Suggestions) != 1 {
		t.Fatal(err)
	}
	for i, id := range []string{"c", "b", "d", "a"} {
		v := p.Decisions[i]
		if v.ID != id || v.Reason == "" || v.When.Start != []int{480, 510, 540, 720}[i] || v.Estimated != (i == 0) {
			t.Fatal(v)
		}
	}
	d.Free = d.Free[:1]
	d.Activities[3].Minutes = 70
	p, err = d.Propose(nil, nil)
	if err != nil || p.Decisions[3].When != nil || p.Decisions[3].ID != "d" {
		t.Fatal(p)
	}
	d.Activities[3].Due = ""
	d.Activities[3].Minutes = 30
	p, err = d.Propose(nil, History{"d": {Deferred: 2}})
	if err != nil || p.Decisions[0].ID != "d" {
		t.Fatal(p)
	}
}
func TestReviewSwap(t *testing.T) {
	d := day()
	initial, _ := d.Propose(nil, nil)
	final, err := d.Revise([]string{"e"}, []Placement{{"e", Slot{540, 600}}, {"c", Slot{720, 745}}}, nil)
	if err != nil || final.Decisions[0].ID != "b" || final.Decisions[2].Minutes != 25 || final.Decisions[2].Estimated {
		t.Fatal(final)
	}
	src := Source{"list", "task", "散歩", "version"}
	keep := map[string]bool{"d": true}
	for _, v := range [][]Source{nil, {src, src}, {{}}} {
		if _, e := ReviewChanges(initial, final, map[string][]Source{"a": v}, keep); e != ErrSelection {
			t.Fatal(e)
		}
	}
	sources := map[string][]Source{"a": {src}}
	if _, e := ReviewChanges(initial, final, sources, nil); e != ErrSelection {
		t.Fatal(e)
	}
	r, err := ReviewChanges(initial, final, sources, keep)
	if err != nil || len(r.Events) != 3 || len(r.Delete) != 1 || r.Delete[0] != src || len(r.Create) != 1 || r.Create[0].ID != "d" {
		t.Fatal(r)
	}
	unchanged, err := ReviewChanges(initial, initial, sources, nil)
	if err != nil || len(unchanged.Delete) != 0 || len(unchanged.History.Deferred) != 0 {
		t.Fatal(unchanged)
	}
	records := map[string]Outcome{"key": r.History}
	records["key"] = r.History
	h, err := Summarize(records)
	if err != nil || len(h) != 2 || h["a"].Deferred != 1 || h["d"].Deferred != 1 {
		t.Fatal(h)
	}
	r.History.Missed = []string{"e"}
	records["key"] = r.History
	h, err = Summarize(records)
	if err != nil || h["e"].Missed != 1 {
		t.Fatal(h)
	}
}
func TestConstraints(t *testing.T) {
	for _, change := range []func(*Day){
		func(d *Day) { d.Date = "2031-02-29" },
		func(d *Day) { d.Free[0].Start = -1 },
		func(d *Day) { d.Free[0].End = 730 },
		func(d *Day) { d.Activities[0].ID = "b" },
		func(d *Day) { d.Activities[1].Fixed = nil },
		func(d *Day) { d.Activities[1].Fixed = &Slot{510, 620} },
		func(d *Day) { d.Activities[1].Optional = true },
		func(d *Day) { d.Activities[0].Priority = "other" },
		func(d *Day) { d.Activities[0].Fixed = &Slot{0, 1} },
	} {
		d := day()
		change(&d)
		if _, e := d.Propose(nil, nil); e != ErrPlan {
			t.Fatal(d)
		}
	}
	for _, v := range [][]Placement{
		{{"a", Slot{500, 520}}}, {{"a", Slot{720, 751}}}, {{"a", Slot{480, 510}}, {"c", Slot{500, 510}}},
		{{"b", Slot{720, 750}}}, {{"a", Slot{480, 510}}, {"a", Slot{720, 750}}}, {{"e", Slot{540, 600}}},
	} {
		if _, e := day().Revise(nil, v, nil); e != ErrPlan {
			t.Fatal(v)
		}
	}
	for _, v := range []Outcome{
		{Included: []string{"a", "a"}}, {Deferred: []string{"a", "a"}}, {Missed: []string{"b"}},
	} {
		if _, e := Summarize(map[string]Outcome{"key": v}); e != ErrPlan {
			t.Fatal(v)
		}
	}
}
func TestSharedSource(t *testing.T) {
	initial, _ := day().Propose(nil, nil)
	final, _ := day().Revise(nil, []Placement{{"c", Slot{480, 510}}, {"d", Slot{540, 600}}}, nil)
	s := Source{"list", "task", "source", "v"}
	if _, err := ReviewChanges(initial, final, map[string][]Source{"a": {s}, "c": {s}}, nil); err != ErrSelection {
		t.Fatal(err)
	}
}
