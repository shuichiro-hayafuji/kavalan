package consult

import "testing"

func TestPayCorrectionUsesPaymentAndEligibleFacts(t *testing.T) {
	const key = "salary/2032-03"
	const id = "series/" + key
	const payment = "2032-04-03"
	const use = "2032-03-31"
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15}
	s.Schedule.Rules = []Series{{ID: "salary", Category: "給与", First: use, Every: 1, Yen: 81000, Exceptions: map[string]Adjustment{"2032-03": {Payment: payment}}}}
	s.Facts = []Fact{{ID: id, Date: payment, Category: "給与", Yen: yen(81000), Confidence: "estimated"}}
	q := FactIntent{Category: "給与", Date: payment, NetIncome: true, Yen: yen(82000)}
	rows, e := s.payCorrections(q)
	if e != nil || len(rows) != 1 || rows[0].Key != key || rows[0].Use != use || rows[0].Payment != payment {
		t.Fatal(e, rows)
	}
	for i, mutate := range []func(*Snapshot, *FactIntent){
		func(_ *Snapshot, v *FactIntent) { v.Date = use },
		func(_ *Snapshot, v *FactIntent) { v.Date = "" },
		func(_ *Snapshot, v *FactIntent) { v.Category = "賞与" },
		func(_ *Snapshot, v *FactIntent) { v.Update = true },
		func(_ *Snapshot, v *FactIntent) { v.NetIncome = false },
		func(a *Snapshot, _ *FactIntent) { a.Facts[0].Confidence = "confirmed" },
		func(a *Snapshot, _ *FactIntent) { a.Facts[0].Yen = yen(100) },
		func(a *Snapshot, _ *FactIntent) { a.Facts[0].Date = use },
		func(a *Snapshot, _ *FactIntent) { a.Evidence = map[string]Evidence{id: {Included: true}} },
		func(a *Snapshot, _ *FactIntent) { a.linked = map[string]string{id: "bank"} },
	} {
		a, v := clone(s), q
		mutate(&a, &v)
		rows, e := a.payCorrections(v)
		if e != nil || len(rows) != 0 {
			t.Fatal(i, e, rows)
		}
	}
}
