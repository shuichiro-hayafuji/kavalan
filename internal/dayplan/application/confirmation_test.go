package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestConfirmationScope(t *testing.T) {
	now := time.Unix(10, 0)
	if !Expired(dayplan.Event, now, now) || Expired(dayplan.Event, now.Add(time.Second), now) || Expired(dayplan.Task, now, now) {
		t.Fatal("開始時刻")
	}
	src := dayplan.Source{ListID: "list", TaskID: "task", Title: "fixture", Revision: "v1"}
	review := dayplan.Review{Delete: []dayplan.Source{src}}
	ids := []string{"task"}
	if !ConfirmSelection(review, "v1", "v1", ids) || ConfirmSelection(review, "v2", "v1", ids) || ConfirmSelection(review, "v1", "v1", nil) {
		t.Fatal("削除の確認範囲")
	}
	revised := src
	revised.Revision = "v2"
	if RemovalState(src, revised, dayplan.Ready) != dayplan.Mismatch || RemovalState(src, src, dayplan.Ready) != dayplan.Ready || RemovalState(src, revised, dayplan.Missing) != dayplan.Confirmed {
		t.Fatal("削除の保留")
	}
	prev := []string{"a", "b"}
	next, changed, err := MarkMissed(prev, prev, "a", false)
	if err != nil || !changed || len(next) != 1 || next[0] != "b" || prev[0] != "a" {
		t.Fatal("取消")
	}
	if _, changed, err = MarkMissed(prev, next, "a", false); err != nil || changed {
		t.Fatal("再送")
	}
}

func TestCancelBeforeDelivery(t *testing.T) {
	for _, remove := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		f := &fakeDelivery{verified: true}
		writes := []dayplan.Progress{{Outcome: dayplan.Unchecked}}
		if remove {
			writes[0] = dayplan.Progress{ID: "created", Outcome: dayplan.Confirmed}
		}
		deletes := []dayplan.State{dayplan.Unchecked}
		saved := 0
		err := Resume(ctx, writes, deletes, f, func() error { saved++; cancel(); return nil })
		cancel()
		if !errors.Is(err, context.Canceled) || f.writes != 0 || f.deletes != 0 || !Pending(writes, deletes) || saved != 2 || writes[0].Outcome == dayplan.Unknown || deletes[0] != dayplan.Unchecked {
			t.Fatal(remove, err, f)
		}
	}
}
