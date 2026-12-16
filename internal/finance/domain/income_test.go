package domain

import (
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestEstimatedIncomeTiming(t *testing.T) {
	w := Window{Start: "2032-02-15", End: "2032-03-14"}
	amount := int64(1)
	entry := func(id string) Entry { return Entry{Fact: Fact{id, "fixture", w.Start, &amount, "estimated"}} }
	entries := []Entry{entry("one"), entry("two"), entry("done"), entry("linked"), entry("confirmed")}
	entries[2].Included = true
	entries[3].Linked = true
	entries[4].Confidence = "confirmed"
	base, e := Events(entries)
	if e != nil {
		t.Fatal(e)
	}
	before := append([]forecast.Event(nil), base...)
	first := IncomeDelay{"one", w.End, false}
	for _, bad := range []IncomeDelay{first, {"two", w.Start, false}, {"two", "2032-03-15", false}, {"two", "2032-02-31", false}, {"two", w.End, true}, {"done", "", true}, {"linked", "", true}, {"confirmed", "", true}} {
		if _, _, e = w.ApplyIncomeTiming(base, entries, false, []IncomeDelay{first, bad}); e != ErrChange || !reflect.DeepEqual(before, base) {
			t.Fatal(bad, e)
		}
	}
	result, count, e := w.ApplyIncomeTiming(base, entries, false, []IncomeDelay{first, {"two", "", true}})
	if e != nil || count != 0 || len(result) != 2 || result[0].Original != w.Start || base[0].Date != w.End || base[1].Yen != nil || base[2].Yen == nil {
		t.Fatal(result, count, e)
	}
	if _, count, e = w.ApplyIncomeTiming(before, entries, true, nil); e != nil || count != 2 || before[2].Yen == nil {
		t.Fatal(count, e)
	}
}
