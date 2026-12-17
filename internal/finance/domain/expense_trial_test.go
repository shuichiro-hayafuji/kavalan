package domain

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestExpenseTrial(t *testing.T) {
	w := Window{Start: "2032-02-01", End: "2032-02-29"}
	n := int64(-5)
	l := BillAllocation{Occurrence: Occurrence{Key: "a", Payment: w.End, Card: "A", Category: "会費"}, Remaining: n, Review: true}
	var entries []Entry
	for _, id := range []string{"series/a", "purchase/a", "bill/a", "manual"} {
		entries = append(entries, Entry{Fact: Fact{ID: id, Category: l.Category, Date: l.Payment, Yen: &n, Confidence: "unknown"}})
	}
	events, e := Events(entries)
	if e != nil {
		t.Fatal(e)
	}
	for _, scope := range []*CardMonth{{"A", "2032-01"}, {"B", "2032-02"}} {
		c, err := w.PendingCards(entries, events, []BillAllocation{l}, scope)
		if err != nil || len(c.Charges) != 0 {
			t.Fatal(c, err)
		}
	}
	cards, err := w.PendingCards(entries, events, []BillAllocation{l, l}, nil)
	if err != nil || cards.Amount != 5 || len(cards.Charges) != 1 {
		t.Fatal(cards, err)
	}
	combined, err := w.WithSingleExpenses(entries, events, cards.Charges)
	if err != nil || combined.Amount != 10 || len(combined.Items) != 2 || combined.Items[0].Card != "A" {
		t.Fatal(combined, err)
	}
	for _, v := range events {
		if v.Yen != nil {
			t.Fatal("試算前の値が変わった")
		}
	}
	flags := map[string]bool{}
	cards.Apply(events, flags)
	combined.Apply(events, flags)
	if len(flags) != 2 || !flags["fact/series/a"] || !flags["fact/manual"] {
		t.Fatal(flags)
	}
	events[0] = forecast.Event{ID: events[0].ID, Date: w.Start}
	if c, err := w.PendingCards(entries, events, []BillAllocation{l}, nil); err != nil || c.Amount != 0 {
		t.Fatal(c, err)
	}
}

func TestPendingExpenseScope(t *testing.T) {
	w := Window{Start: "2032-02-01", End: "2032-02-29"}
	n := int64(-5)
	l := BillAllocation{Occurrence: Occurrence{Key: "a", Payment: w.End, Card: "A", Category: "会費"}, Remaining: n, Review: true}
	var entries []Entry
	for _, id := range []string{"series/a", "manual"} {
		entries = append(entries, Entry{Fact: Fact{ID: id, Category: l.Category, Date: l.Payment, Yen: &n, Confidence: "unknown"}})
	}
	scope := &CardMonth{Card: "A", Month: "2032-02"}
	for _, tc := range []struct {
		scope *CardMonth
		all   bool
		count int
		err   error
	}{
		{nil, true, 2, nil}, {scope, true, 0, ErrChange}, {scope, false, 1, nil}, {&CardMonth{Card: "B", Month: "2032-02"}, false, 0, nil},
	} {
		events, err := Events(entries)
		if err != nil {
			t.Fatal(err)
		}
		trial, err := w.PendingExpenses(entries, events, []BillAllocation{l, l}, tc.all, tc.scope)
		if err != tc.err || trial.Amount != int64(tc.count)*5 {
			t.Fatal(tc, trial, err)
		}
		flags := map[string]bool{}
		trial.Apply(events, flags)
		var total int64
		for _, event := range events {
			if event.Yen != nil {
				total -= *event.Yen
			}
		}
		if total != trial.Amount || len(flags) != tc.count || trial.Count() != tc.count {
			t.Fatal(total, flags)
		}
	}
}
