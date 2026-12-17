package domain

import "testing"

func TestEditablePending(t *testing.T) {
	w := Window{Start: "2032-02-14", End: "2032-02-16"}
	e := Entry{Fact: Fact{ID: "a", Confidence: "unknown"}}
	for _, id := range []string{"purchase/a", "bill/a", "csv/a", "series/a"} {
		row := e
		row.ID = id
		if w.EditablePending(row) || !w.Unknown(row) {
			t.Fatal(id)
		}
	}
	before, after, included, linked := e, e, e, e
	before.Date = "2032-02-13"
	after.Date = "2032-02-17"
	included.Included = true
	linked.Linked = true
	rows := []Entry{before, after, included, linked}
	if w.PendingSummary(rows) != nil {
		t.Fatal(rows)
	}
	if r := w.PendingSummary(append(rows, e)); r == nil || *r != (PendingSummary{MissingBoth: 1}) {
		t.Fatal(r)
	}
}
