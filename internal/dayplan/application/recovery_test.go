package application

import (
	"context"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestPreviewAndConfirm(t *testing.T) {
	d := Draft{Day: dayplan.Day{Date: "2032-02-29", Free: []dayplan.Slot{{Start: 480, End: 540}}, Activities: []dayplan.Activity{{ID: "a", Title: "散歩", Minutes: 30, Priority: dayplan.Low}}}}
	p, err := d.Preview()
	if err != nil || len(p.Review.Events) != 1 || p.Review.Events[0].ID != "a" {
		t.Fatal(p, err)
	}
	prior := "a"
	for _, c := range []struct {
		expected, current       string
		previous                *string
		matches, accept, replay bool
	}{
		{"a", "a", nil, true, true, false}, {"a", "a", &prior, false, true, true}, {"a", "b", nil, true, false, false}, {"a", "a", nil, false, false, false}, {"b", "b", &prior, true, false, false}, {"", "", nil, true, false, false},
	} {
		if ok, replay := Confirmation(c.expected, c.current, c.previous, c.matches); ok != c.accept || replay != c.replay {
			t.Fatal(c)
		}
	}
}

type fakeDelivery struct {
	writes, reads, deletes int
	verified               bool
}

func (*fakeDelivery) Expired(int) bool { return false }
func (f *fakeDelivery) Create(context.Context, int) dayplan.Result {
	f.writes++
	return dayplan.Result{Write: dayplan.Confirmed, ReadBack: dayplan.Unavailable, ExternalID: "created"}
}
func (f *fakeDelivery) Reconcile(_ context.Context, _ int, id string) (string, dayplan.State) {
	f.reads++
	if f.verified && id == "created" {
		return id, dayplan.Confirmed
	}
	return id, dayplan.Missing
}
func (f *fakeDelivery) Remove(context.Context, int) dayplan.State {
	f.deletes++
	return dayplan.Confirmed
}

func TestResume(t *testing.T) {
	f := new(fakeDelivery)
	ctx := t.Context()
	writes := []dayplan.Progress{{Outcome: dayplan.Unchecked}}
	deletes := []dayplan.State{dayplan.Unchecked}
	if err := Resume(ctx, writes, deletes, f, func() error { return context.Canceled }); err != context.Canceled || f.writes+f.deletes != 0 {
		t.Fatal(err, f)
	}
	writes[0] = dayplan.Progress{Outcome: dayplan.Unchecked}
	save := func() error { return nil }
	for i := 0; i < 2; i++ {
		if err := Resume(ctx, writes, deletes, f, save); err != nil || writes[0].Outcome != dayplan.Unknown || deletes[0] != dayplan.Unchecked || f.deletes != 0 || f.writes != 1 {
			t.Fatal(err, f)
		}
	}
	f.verified = true
	for i := 0; i < 2; i++ {
		if err := Resume(ctx, writes, deletes, f, save); err != nil || writes[0].Outcome != dayplan.Confirmed || deletes[0] != dayplan.Confirmed || f.writes != 1 || f.reads != 2 || f.deletes != 1 {
			t.Fatal(err, f)
		}
	}
}

func TestCheckUnknownMixed(t *testing.T) {
	f := &fakeDelivery{verified: true}
	writes := []dayplan.Progress{
		{Outcome: dayplan.Unchecked}, {Outcome: dayplan.Failed}, {Outcome: dayplan.Skipped},
		{Outcome: dayplan.Confirmed}, {Outcome: dayplan.Unknown, ID: "created"}, {Outcome: dayplan.Unknown},
	}
	saves := 0
	save := func() error { saves++; return nil }
	for range 2 {
		if err := CheckUnknown(t.Context(), writes, f, save); err != nil {
			t.Fatal(err)
		}
	}
	if f.reads != 3 || f.writes != 0 || f.deletes != 0 || saves != 2 ||
		writes[0].Outcome != dayplan.Unchecked || writes[1].Outcome != dayplan.Failed ||
		writes[2].Outcome != dayplan.Skipped || writes[3].Outcome != dayplan.Confirmed ||
		writes[4].Outcome != dayplan.Confirmed || writes[5].Outcome != dayplan.Unknown || writes[5].Detail != dayplan.Missing {
		t.Fatal(writes, f, saves)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := CheckUnknown(ctx, writes, f, save); err != context.Canceled || f.reads != 3 {
		t.Fatal("取消後に通信しました", err)
	}
}
