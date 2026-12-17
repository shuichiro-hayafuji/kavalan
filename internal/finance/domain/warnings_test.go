package domain

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"reflect"
	"testing"
)

func TestWarningDates(t *testing.T) {
	const first, last = "2032-02-14", "2032-02-15"
	w := Window{Start: first, End: last}
	n := int64(-1)
	entries := []Entry{
		{Fact: Fact{Category: "A", Date: first, Confidence: "unknown"}},
		{Fact: Fact{Category: "A", Date: first, Confidence: "unknown"}},
		{Fact: Fact{Category: "B", Date: first, Confidence: "unknown", Yen: &n}},
		{Fact: Fact{Category: "C", Date: last, Confidence: "unknown"}, Linked: true},
		{Fact: Fact{Category: "D", Date: last, Confidence: "unknown"}, Included: true},
		{Fact: Fact{Category: "E", Date: "2032-02-16", Confidence: "unknown"}},
		{Fact: Fact{Category: "F", Confidence: "unknown"}},
	}
	required := forecast.Report{Days: []forecast.Day{{Date: first}, {Date: last}}}
	planned := forecast.Report{Days: []forecast.Day{{Date: first}, {Date: last, DebitFirstGap: 1}}}
	want := map[string]DayWarning{first: {Required: true, Planned: true, Missing: []string{"A", "A"}, Awaiting: []string{"B"}}, last: {Planned: true}}
	if got := w.Warnings(entries, required, planned); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	required.Days[1].Closing = -1
	if got := w.Warnings(nil, required, planned); len(got) != 1 || !got[last].Required || !got[last].Planned {
		t.Fatal(got)
	}
}

func TestMealBudgetSelection(t *testing.T) {
	if got := MealBudgets(nil); got == nil || len(got) != 0 {
		t.Fatal(got)
	}
	got := MealBudgets([]Budget{
		{ID: "a", Category: "食費", Start: "2032-02-15", End: "2032-03-14", Limit: 20, Spent: 21},
		{ID: "b", Category: "食費", Start: "2032-02-15", End: "2032-03-14", Limit: 30, Spent: 20},
		{ID: "c", Category: "日用品", Limit: 10},
	})
	if len(got) != 2 || got[0].Remaining != -1 || got[1].Remaining != 10 || got[1].ID != "b" || got[0].Start != "2032-02-15" || got[0].End != "2032-03-14" {
		t.Fatal(got)
	}
}
