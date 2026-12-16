package consult

import (
	"errors"
	"reflect"
	"testing"
)

func TestInvoiceCardTargets(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	save := func(r ScheduleReview, op string) {
		t.Helper()
		if r.ID == "" {
			t.Fatal("empty confirmation")
		}
		if _, err := b.Import(ConfirmImport{r.ID, r.Version, op}); err != nil {
			t.Fatal(err)
		}
	}
	rule := Series{ID: "fee", Category: "月額", Card: "青", First: "2032-02-14", Last: "2032-02-14", Every: 1, PaymentDay: 15, Yen: -3}
	bill := Bill{Card: "青", Amount: 10, Payment: "2032-02-15", Included: map[string]int64{"fee/2032-02": 3}}
	seed, err := b.ReviewSchedule(ScheduleInput{Version: "v1", Bills: []Bill{bill}, Rules: []Series{rule}})
	if err != nil {
		t.Fatal(err)
	}
	save(seed, "seed")
	src := InvoiceSource{"myjcb", "card-a", "2032-02-16"}
	options, pref := b.Snapshot().Schedule.targets(src)
	if pref != "" || !reflect.DeepEqual(options, []invoiceTarget{{Card: "青", ExistingMonth: true}, {Card: "card-a", New: true}}) {
		t.Fatal(options, pref)
	}
	bill.Payment = src.Payment
	bill.Amount = 14
	bill.Confirmed = true
	in := ScheduleInput{InvoiceSource: &src, Version: b.Snapshot().Version, Bills: []Bill{bill}}
	review, err := b.ReviewSchedule(in)
	if err != nil || len(review.BillDifferences) != 1 || review.BillDifferences[0].Delta != 4 || review.Schedule.Lines[0].Remaining != 0 {
		t.Fatal(err, review.BillDifferences)
	}
	b.Discard(review.ID)
	if b.Snapshot().Schedule.CardAliases != nil || b.Snapshot().Schedule.InvoiceCards != nil {
		t.Fatal("saved before confirmation")
	}
	review, err = b.ReviewSchedule(in)
	if err != nil {
		t.Fatal(err)
	}
	save(review, "verified")
	b = openTest(t, p, z)
	s := b.Snapshot()
	options, pref = s.Schedule.targets(src)
	if pref != "青" || len(options) != 1 || len(s.Schedule.Bills) != 1 || s.Schedule.Bills[0].Included["fee/2032-02"] != 3 {
		t.Fatal(options, pref)
	}
	s.Schedule.CardAliases[src.key()] = "bad"
	s.Schedule.InvoiceCards[src.monthKey()] = "bad"
	if _, card := b.Snapshot().Schedule.targets(src); card != "青" {
		t.Fatal("alias escaped clone")
	}
	if _, err = b.ReviewSchedule(in); !errors.Is(err, ErrStale) {
		t.Fatal("version", err)
	}
	in.Version = s.Version
	if replay, err := b.ReviewSchedule(in); err != nil || replay.ID != "" {
		t.Fatal("duplicate", err)
	}
	in.Bills[0].Card = "card-a"
	if _, err := b.ReviewSchedule(in); !errors.Is(err, ErrSchedule) {
		t.Fatal("changed imported month", err)
	}
	march := InvoiceSource{"myjcb", "card-a", "2032-03-16"}
	if _, card := b.Snapshot().Schedule.targets(march); card != "青" {
		t.Fatal("preference")
	}
	next := ScheduleInput{Version: s.Version, InvoiceSource: &march, Bills: []Bill{{Payment: march.Payment, Card: "card-a", Amount: 11, Confirmed: true}}}
	changed, err := b.ReviewSchedule(next)
	if err != nil {
		t.Fatal(err)
	}
	save(changed, "different")
	s = b.Snapshot()
	if _, card := s.Schedule.targets(src); card != "青" {
		t.Fatal("lost February")
	}
	if _, card := s.Schedule.targets(InvoiceSource{"myjcb", "card-a", "2032-04-15"}); card != "card-a" {
		t.Fatal("April")
	}
	choices, _ := s.Schedule.targets(InvoiceSource{"amex", "card-a", "2032-04-15"})
	for _, v := range choices {
		if v.Card == "青" || v.Card == "card-a" {
			t.Fatal("cross-provider collision")
		}
	}
}
func TestInvoiceInvalidTarget(t *testing.T) {
	b := testBook(t)
	src := InvoiceSource{"myjcb", "sample", "2032-02-15"}
	for _, alter := range []func(*ScheduleInput){
		func(in *ScheduleInput) { in.InvoiceSource.Alias = "a/b" },
		func(in *ScheduleInput) { in.InvoiceSource.Service = "bank" },
		func(in *ScheduleInput) { in.InvoiceSource.Payment = "invalid" },
		func(in *ScheduleInput) { in.Bills[0].Payment = "2032-03-15" },
		func(in *ScheduleInput) { in.Bills[0].Confirmed = false },
		func(in *ScheduleInput) { in.Bills[0].Card = "other" },
		func(in *ScheduleInput) { in.Bills = nil },
		func(in *ScheduleInput) { in.Bills = append(in.Bills, in.Bills[0]) },
	} {
		copy := src
		in := ScheduleInput{Version: "v1", InvoiceSource: &copy, Bills: []Bill{{Card: "sample", Payment: src.Payment, Amount: 9, Confirmed: true}}}
		alter(&in)
		if _, err := b.ReviewSchedule(in); !errors.Is(err, ErrSchedule) {
			t.Fatal("invalid target", err)
		}
	}
}
