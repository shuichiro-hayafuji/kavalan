package consult

import (
	"reflect"
	"testing"
)

func TestSettledScheduleReview(t *testing.T) {
	bill := Bill{Card: "A", Payment: "2032-02-10", Amount: 8, Confirmed: true}
	bills := []Bill{bill}
	plan, err := BuildSchedule("2032-02-10", "2032-03-14", nil, bills)
	if err != nil {
		t.Fatal(err)
	}
	row := plan.Rows[0]
	row.Evidence.Included = true
	s := Snapshot{Version: "sample", Start: "2032-02-10", End: "2032-03-14", Anchor: 15, Opening: 70, AsOf: "2032-02-10T15:00:00+09:00", BalanceSource: "fixture",
		Schedule: ScheduleData{Bills: bills}, Facts: []Fact{row.Fact, {ID: "manual", Category: "手入力", Date: "2032-02-12", Yen: yen(-3), Confidence: "confirmed"}}, Evidence: map[string]Evidence{row.Fact.ID: row.Evidence}}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	prior := b.Snapshot()
	for _, change := range []Bill{
		{Card: "A", Payment: bill.Payment, Amount: 9, Confirmed: true},
		{Card: "A", Payment: "2032-02-11", Amount: 8, Confirmed: true},
		{Card: "A", Payment: bill.Payment, Amount: 8},
	} {
		r, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{change}})
		if e != ErrConflict || r.ID != "" || len(b.pending) > 0 || !reflect.DeepEqual(b.Snapshot(), prior) {
			t.Fatal(e, r.ID)
		}
	}
	r, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{{Card: "A", Payment: "2032-03-10", Amount: 5}}})
	if e != nil || r.ID == "" || len(r.Changes) != 1 {
		t.Fatal(e)
	}
	for range 2 {
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, "next"}); e != nil {
			t.Fatal(e)
		}
	}
	after := b.Snapshot()
	flow, e := after.Cashflow()
	if e != nil || !after.Evidence[row.Fact.ID].Included || len(after.Facts) != 3 || flow.Required.Days[len(flow.Required.Days)-1].Closing != 62 {
		t.Fatal("duplicate or lost payment", e)
	}
}
