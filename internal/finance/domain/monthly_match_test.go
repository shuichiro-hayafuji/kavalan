package domain

import "testing"

func TestMonthlyMatch(t *testing.T) {
	const since = "2032-02-29"
	m := NewMonthlyMatch("Video Plus", "A", "a", 7, map[string]bool{"monthly-b": true}, []BundleLink{{Part: "monthly-b-part-1", Rule: "saved"}})
	for _, tc := range []struct {
		r    Series
		want bool
	}{
		{Series{ID: "monthly-a-part-1", Yen: -1}, true},
		{Series{ID: "monthly-b-part-2", Yen: -1}, true},
		{Series{ID: "saved", Yen: -1}, true},
		{Series{ID: "saved", Yen: -1, Last: "2032-02-28"}, false},
		{Series{Card: "A", Yen: -7}, true},
		{Series{Card: "B", Yen: -7}, false},
		{Series{Card: "A", Yen: 7}, false},
	} {
		if m.MatchesRule(tc.r, since) != tc.want {
			t.Fatal(tc)
		}
	}
	n := int64(-3)
	e := Entry{Fact: Fact{ID: "plan", Date: since, Category: "  video　plus ", Yen: &n}}
	if !m.MatchesEntry(e, since) {
		t.Fatal(e)
	}
	e.Included = true
	if m.MatchesEntry(e, since) {
		t.Fatal(e)
	}
}
