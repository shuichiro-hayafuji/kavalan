package consult

import (
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

func TestRecheckOriginalExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, h, c := appFixture(t)
		th, _ := b.thread(c.ThreadID)
		th.expires = time.Now().Add(time.Minute)
		id, err := b.StartThread()
		if err != nil {
			t.Fatal(err)
		}
		other, _ := b.thread(id)
		if _, err = other.Discuss(t.Context(), b.Snapshot(), 0, "別の試算", twoOptions); err != nil {
			t.Fatal(err)
		}
		other.expires = time.Now().Add(time.Hour)
		changeIncome(t, b)
		saved := b.Snapshot()
		time.Sleep(time.Minute - time.Nanosecond)
		if w := request(h, "recheck", encodeChoice(c)); w.Code != 200 {
			t.Fatal(w.Code)
		}
		time.Sleep(time.Nanosecond)
		if w := request(h, "recheck", encodeChoice(c)); w.Code != 409 {
			t.Errorf("original expiry: %d", w.Code)
		}
		c.ThreadID = id
		if w := request(h, "recheck", encodeChoice(c)); w.Code != 200 {
			t.Fatal("unrelated thread", w.Code)
		}
		time.Sleep(14 * time.Minute)
		if w := request(h, "recheck", encodeChoice(c)); w.Code != 409 {
			t.Fatal("grace period", w.Code)
		}
		if !reflect.DeepEqual(saved, b.Snapshot()) {
			t.Fatal("trial persisted")
		}
	})
}

func TestRecheckExpenseExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, h, c := updatedExpenseWithTTL(t, Fact{ID: "pay", Category: "updated", Date: "2032-04-14", Yen: yen(6000), Confidence: "confirmed"}, time.Minute)
		saved := b.Snapshot()
		if w := request(h, "recheck/expense", encodeChoice(c)); w.Code != 200 {
			t.Fatal(w.Code)
		}
		time.Sleep(time.Minute + time.Second)
		if w := request(h, "recheck/expense", encodeChoice(c)); w.Code != 409 {
			t.Errorf("expense expiry: %d", w.Code)
		}
		if !reflect.DeepEqual(saved, b.Snapshot()) {
			t.Fatal("trial persisted")
		}
	})
}

func TestRecheckAfterAnotherUpdate(t *testing.T) {
	b, h, c := appFixture(t)
	changeIncome(t, b)
	s := b.Snapshot()
	row := s.Facts[1]
	row.Yen = yen(62)
	rev, err := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: row, Evidence: Evidence{Source: "fixture"}, Select: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{rev.ID, rev.Version, "second-update"}); err != nil {
		t.Fatal(err)
	}
	if w := request(h, "recheck", encodeChoice(c)); w.Code != 409 {
		t.Fatal(w.Code)
	}
}
