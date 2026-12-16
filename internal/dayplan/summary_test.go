package dayplan

import "testing"

func TestRecordedWeek(t *testing.T) {
	event := func(id string, start int) Decision {
		return Decision{Activity: Activity{ID: id, Title: id}, When: &Slot{Start: start, End: start + 10}}
	}
	days := []RecordedDay{
		{"2032-03-21", []Decision{event("end", 30)}, nil},
		{"2032-03-15", []Decision{event("later", 60), event("first", 30)}, []string{"later"}},
		{"2032-03-22", []Decision{event("other", 12)}, nil},
		{"2032-03-14", []Decision{event("previous", 10)}, nil},
	}
	for _, details := range []bool{false, true} {
		got, err := SummarizeWeek(days, "2032-03-15", "2032-03-21", details)
		if err != nil || got.Planned != 3 || got.Missed != 1 {
			t.Fatal(got, err)
		}
		if !details && got.Plans != nil {
			t.Fatal("unexpected plan titles")
		}
		if details && (len(got.Plans) != 3 || got.Plans[0].Title != "first" || !got.Plans[1].Missed || got.Plans[2].Title != "end") {
			t.Fatal(got)
		}
	}
	days[0].Events[0].When = nil
	if _, err := SummarizeWeek(days, "2032-03-15", "2032-03-21", true); err == nil {
		t.Fatal("missing time")
	}
}
