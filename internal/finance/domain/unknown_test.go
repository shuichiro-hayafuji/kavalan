package domain

import "testing"

func TestUnknownThrough(t *testing.T) {
	w := Window{Start: "2032-02-29", End: "2032-03-15"}
	zero, pos, neg := int64(0), int64(1), int64(-1)
	entries := []Entry{
		{Fact: Fact{Confidence: "unknown", Yen: &pos}},
		{Fact: Fact{Confidence: "unknown", Date: w.Start, Yen: &neg}},
		{Fact: Fact{Confidence: "unknown", Date: w.End, Yen: &zero}},
		{Fact: Fact{Confidence: "unknown"}},
		{Fact: Fact{Confidence: "unknown"}, Included: true},
		{Fact: Fact{Confidence: "unknown"}, Linked: true},
		{Fact: Fact{Confidence: "unknown", Date: "2032-02-28"}},
		{Fact: Fact{Confidence: "estimated", Date: w.Start}},
	}
	want := RoomUnknown{Income: 1, Debit: 1, Undated: 2, MissingAmount: 1}
	if n, u := w.UnknownThrough(entries, w.Start); n != 3 || u != want {
		t.Fatal(n, u)
	}
	want.Zero++
	if n, u := w.UnknownThrough(entries, w.End); n != 4 || u != want {
		t.Fatal(n, u)
	}
}
