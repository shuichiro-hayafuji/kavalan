package consult

import (
	"reflect"
	"testing"
)

func TestBillHistoryRecovery(t *testing.T) {
	primary, backup := privateDir(t), privateDir(t)
	s := Snapshot{Version: "first", Start: "2032-02-01", End: "2032-03-31", Anchor: 15, Opening: 100}
	b, e := OpenLocalBook(primary, backup, s)
	if e != nil {
		t.Fatal(e)
	}
	save := func(id string, bills ...Bill) {
		t.Helper()
		r, e := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Bills: bills})
		if e != nil || r.ID == "" {
			t.Fatal(id, e)
		}
		for range 2 {
			if _, e = b.Import(ConfirmImport{r.ID, r.Version, id}); e != nil {
				t.Fatal(e)
			}
		}
	}
	a := Bill{Card: "A", Payment: "2032-02-16", Amount: 35}
	z := Bill{Card: "A", Payment: "2032-03-16", Amount: 18}
	other := Bill{Card: "B", Payment: "2032-02-16", Amount: 11}
	save("first", a, z, other)
	first := b.Snapshot()
	if !first.Schedule.BillHistory[billKey(a)].First {
		t.Fatal("初回登録")
	}
	a.Payment = "2032-02-19"
	a.Amount = 31
	a.Confirmed = true
	z.Amount = 21
	save("second", a, z)
	previous := BillRevision{Payment: "2032-02-16", Amount: 35}
	history := b.Snapshot().Schedule.BillHistory
	if history[billKey(a)] != previous || history[billKey(z)].Amount != 18 || !history[billKey(other)].First {
		t.Fatal(history)
	}
	delete(history, billKey(a))
	a.Included = map[string]int64{}
	unchanged, e := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{a}})
	if e != nil || unchanged.ID != "" || len(unchanged.BillDifferences) != 0 {
		t.Fatal(e, unchanged.BillDifferences)
	}
	z.Confirmed = true
	save("third", z)
	trial := a
	trial.Amount = 12
	discarded, e := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{trial}})
	if e != nil || discarded.ID == "" {
		t.Fatal(e)
	}
	b.Discard(discarded.ID)
	point, e := LocalCheckpoint(primary, backup)
	if e != nil {
		t.Fatal(e)
	}
	target := privateDir(t)
	if e = RestoreCheckpoint(target, backup, point); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{primary, target} {
		reopened, e := OpenLocalBook(path, backup, Snapshot{})
		if e != nil {
			t.Fatal(e)
		}
		got := reopened.Snapshot()
		history = got.Schedule.BillHistory
		if history[billKey(a)] != previous || history[billKey(z)] != (BillRevision{Payment: z.Payment, Amount: 21}) || !history[billKey(other)].First {
			t.Fatal(history)
		}
		o, e := got.Cashflow()
		if e != nil || o.Required.Days[len(o.Required.Days)-1].Closing != 37 {
			t.Fatal(e)
		}
		found := false
		for _, entry := range o.Entries {
			if inv := entry.Invoice; inv != nil && inv.Card == "A" && inv.Payment == a.Payment {
				found = inv.Confirmed && inv.Total == 31 && inv.Previous != nil && *inv.Previous == previous
			}
		}
		if !found {
			t.Fatal("請求内訳と前回の請求が一致しません")
		}
	}
	legacy := first
	legacy.Schedule.BillHistory = nil
	o, e := legacy.Cashflow()
	if e != nil || o.Entries[0].Invoice == nil || o.Entries[0].Invoice.Previous != nil {
		t.Fatal(e)
	}
}

func TestBillHistoryPostponement(t *testing.T) {
	b := mixedCardBook(t)
	s := b.Snapshot()
	from, to := "bill/A/2032-02", "bill/A/2032-03"
	r, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Postpone: &Postpone{"soap", from, to, yen(2)}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "move"}); e != nil {
		t.Fatal(e)
	}
	history := b.Snapshot().Schedule.BillHistory
	if history[from].Amount != 26 || history[to].Amount != 20 || reflect.DeepEqual(s.Schedule.BillHistory, history) {
		t.Fatal(history)
	}
}

func TestBillHistoryAllocationOnly(t *testing.T) {
	b := mixedCardBook(t)
	s := b.Snapshot()
	a, z := s.Schedule.Bills[0], s.Schedule.Bills[1]
	// 移動先に未割当の枠を設け、総額を変えずに包含額を移す。
	z.Amount++
	initial, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{z}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{initial.ID, initial.Version, "space"}); e != nil {
		t.Fatal(e)
	}
	s = b.Snapshot()
	a, z = s.Schedule.Bills[0], s.Schedule.Bills[1]
	a.Included["pass/2032-01"]--
	z.Included["pass/2032-01"]++
	r, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{a, z}})
	if e != nil || r.ID == "" || len(r.BillDifferences) != 2 || !reflect.DeepEqual(r.Before.Forecast.Days, r.After.Forecast.Days) {
		t.Fatal(e, r.BillDifferences)
	}
	if _, e = b.Import(ConfirmImport{r.ID, r.Version, "split"}); e != nil {
		t.Fatal(e)
	}
	next := b.Snapshot()
	for _, bill := range next.Schedule.Bills {
		prior := next.Schedule.BillHistory[billKey(bill)]
		if !prior.AllocationChanged || prior.Amount != bill.Amount || prior.Payment != bill.Payment || prior.First {
			t.Fatal(prior)
		}
	}
}
