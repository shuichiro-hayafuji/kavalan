package dayplan

import "testing"

func TestExplicitSourceSelection(t *testing.T) {
	d := Day{Activities: []Activity{{ID: "a", Title: "work"}, {ID: "b", Title: "read", Due: "2032-02-12"}}}
	options := []TaskOption{{"1", "work", "", "rev1"}, {"2", "work", "", "rev2"}, {"3", "read", "2032-02-12", "rev3"}}
	links := map[string]string{"work": "2", "read": "3"}
	got, e := d.LinkSources("list", links, options)
	if e != nil || len(got) != 2 || got["a"][0] != (Source{"list", "2", "work", "rev2"}) || got["b"][0].Revision != "rev3" {
		t.Fatal(got, e)
	}
	if got, e := d.LinkSources("list", nil, options); e != nil || len(got) > 0 {
		t.Fatal("implicit selection")
	}
	for _, change := range []func(*TaskOption){
		func(o *TaskOption) { o.ID = "another" },
		func(o *TaskOption) { o.Title = "renamed" },
		func(o *TaskOption) { o.Due = "" },
		func(o *TaskOption) { o.Revision = "" },
	} {
		updated := append([]TaskOption(nil), options...)
		change(&updated[2])
		if got, e := d.LinkSources("list", links, updated); e != ErrSelection || got != nil {
			t.Fatal(got, e)
		}
	}
	if _, e := d.LinkSources("list", links, append(options, options[1])); e != ErrSelection {
		t.Fatal("duplicate")
	}
	if _, e := d.LinkSources("list", map[string]string{"other": "2"}, options); e != ErrPlan {
		t.Fatal("unmatched")
	}
	r := Review{Delete: []Source{got["a"][0], got["b"][0]}}
	if !r.MatchesDeletion([]string{"2", "3"}) {
		t.Fatal("order")
	}
	for _, ids := range [][]string{nil, {"2"}, {"3", "2"}, {"2", "2"}, {"2", "3", "1"}} {
		if r.MatchesDeletion(ids) {
			t.Fatal(ids)
		}
	}
}
