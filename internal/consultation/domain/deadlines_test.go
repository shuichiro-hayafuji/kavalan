package domain

import "testing"

func TestDeadlineSelection(t *testing.T) {
	var d Deadlines
	const a, b = "2032-02-15", "2032-02-29"
	d.Record("")
	d.Record(a)
	d.Record(a)
	if len(d.Ends) != 1 || !d.Resolve(false) || d.Selected != a {
		t.Fatal(d)
	}
	d.Record(b)
	if d.Resolve(false) || !d.Choosing || d.Expenses {
		t.Fatal(d)
	}
	if d.Choose("2032-03-01") || len(d.Ends) != 2 || d.Selected != a {
		t.Fatal(d)
	}
	if !d.Choose(b) || !d.Resolve(true) || d.Choosing || d.Selected != b {
		t.Fatal(d)
	}
	fresh := Deadlines{Ends: d.Ends}
	if fresh.Resolve(true) || !fresh.Choosing || !fresh.Expenses || fresh.Choose("") || !fresh.Expenses {
		t.Fatal(fresh)
	}
	if !fresh.Choose(a) || fresh.Expenses || fresh.Choosing || fresh.Selected != a {
		t.Fatal(fresh)
	}
}
