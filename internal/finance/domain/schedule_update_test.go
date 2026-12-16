package domain

import (
	"fmt"
	"testing"
)

func TestPartialScheduleUpdate(t *testing.T) {
	a := Bill{Card: "A", Payment: "2032-02-10", Amount: 8}
	b := Bill{Card: "B", Payment: a.Payment, Amount: 9}
	next := Bill{Card: "A", Payment: "2032-03-10", Amount: 10}
	old := ScheduleItems{Rules: []Series{{ID: "a", Yen: -5}, {ID: "b", Yen: -7}}, Bills: []Bill{a, b, next}}
	updated := a
	updated.Payment = "2032-02-15"
	updated.Included = map[string]int64{}
	extra := Bill{Card: "C", Payment: a.Payment}
	r, err := old.Merge(ScheduleItems{Rules: []Series{{ID: "a", Yen: -6}, {ID: "c"}}, Bills: []Bill{extra, updated}})
	if err != nil || len(r.Rules) != 3 || len(r.Bills) != 4 ||
		r.Rules[0].Yen != -6 || r.Rules[1].ID != "b" || r.Rules[2].ID != "c" ||
		r.Bills[0].Payment != updated.Payment || r.Bills[0].Included != nil ||
		r.Bills[1].Card != "B" || r.Bills[2].Payment != next.Payment || r.Bills[3].Card != "C" {
		t.Fatal(r, err)
	}
	if old.Rules[0].Yen != -5 || old.Bills[0].Payment != a.Payment {
		t.Fatal("mutated original")
	}
	for _, change := range []ScheduleItems{
		{Rules: []Series{{ID: "c"}, {ID: "c"}}}, {Rules: []Series{{ID: "a"}, {ID: "a"}}},
		{Bills: []Bill{a, updated}}, {Bills: []Bill{extra, extra}}, {Bills: []Bill{{Payment: "short"}}},
	} {
		if _, err := old.Merge(change); err != ErrSchedule {
			t.Fatal(change, err)
		}
	}
	var full ScheduleItems
	for i := range 1000 {
		full.Rules = append(full.Rules, Series{ID: fmt.Sprint(i)})
	}
	if _, e := full.Merge(full); e != nil {
		t.Fatal(e)
	}
	if _, e := full.Merge(ScheduleItems{Bills: []Bill{extra}}); e != ErrSchedule {
		t.Fatal(e)
	}
}
