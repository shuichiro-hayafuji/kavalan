package application

import (
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestReplaceScheduled(t *testing.T) {
	amount, copyAmount, changed := int64(-8), int64(-8), int64(-9)
	bill := domain.SourcedFact{Fact: domain.Fact{ID: "bill/a", Date: "2032-02-10", Yen: &amount, Confidence: "confirmed"}, Source: "card"}
	settled := bill
	settled.Included = true
	manual := domain.SourcedFact{Fact: domain.Fact{ID: "manual", Yen: &amount}, Source: "user"}
	before := []domain.SourcedFact{bill}
	current := []domain.SourcedFact{settled, manual}
	same := bill
	same.Yen = &copyAmount
	moved := bill
	moved.Date = "2032-02-11"
	edited := bill
	edited.Yen = &changed
	extra := bill
	extra.ID = "bill/b"
	for _, next := range [][]domain.SourcedFact{nil, {extra}, {moved}, {edited}, {same, manual}, {same, same}} {
		out, err := ReplaceScheduled(current, before, next)
		if err != ErrConflict || !reflect.DeepEqual(out, ScheduleUpdate{}) {
			t.Fatal(err, out)
		}
	}
	out, err := ReplaceScheduled(current, before, []domain.SourcedFact{same, extra})
	if err != nil || !reflect.DeepEqual(out.Unmanaged, []domain.Fact{manual.Fact}) || len(out.Changes) != 1 || out.Changes[0].ID != extra.ID || !out.Scheduled[0].Included {
		t.Fatal(out, err)
	}
	if !reflect.DeepEqual(current, []domain.SourcedFact{settled, manual}) || same.Included {
		t.Fatal("input mutation")
	}
	out, err = ReplaceScheduled(before, before, []domain.SourcedFact{extra})
	if err != nil || len(out.Changes) != 2 || out.Changes[0].Before != nil || out.Changes[1].After != nil || out.Changes[1].ID != bill.ID {
		t.Fatal(out, err)
	}
}
