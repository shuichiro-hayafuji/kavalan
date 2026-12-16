package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAllocationSecondChange(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	for _, q := range []string{"日用品に6円確保", compareAllocation} {
		if _, e := th.Discuss(t.Context(), s, th.revision, q, nil); e != nil {
			t.Fatal(e)
		}
	}
	c := Choice{id, s.Version, "apply", th.revision, 1}
	for i, key := range []string{"bill1", "bill2"} {
		debit := Fact{ID: key, Category: key, Date: []string{s.Start, "2031-12-29"}[i], Yen: yen(-3), Confidence: "confirmed"}
		draft, e := book.ReviewFacts(Intake{Version: c.Version, Rows: []Candidate{{Fact: debit, Evidence: Evidence{Source: "test"}, Select: true}}})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = book.Import(ConfirmImport{draft.ID, draft.Version, key}); e != nil {
			t.Fatal(e, key, draft)
		}
		if _, e = book.Adopt(c); !errors.Is(e, ErrStale) {
			t.Fatal(e)
		}
		refreshed, e := book.recheck(c)
		r := refreshed.Reply
		if e != nil || !r.Reallocated || len(r.Proposals) != 2 || r.Proposals[0].Result.Impact.Proposed.Total != 3 || r.Proposals[1].Result.Impact.Proposed.Total != 0 {
			t.Fatal(e, r.Text)
		}
		c = Choice{refreshed.ThreadID, r.Version, "apply-" + key, r.Revision, 2}
	}
	before := book.Snapshot()
	tampered := c
	tampered.Number = 3
	if _, e := book.Adopt(tampered); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	a, e := book.Adopt(c)
	if e != nil || a.Coverage.Total != 0 {
		t.Fatal(e)
	}
	before.Version = a.Version
	before.Budgets[1].Limit = 6
	before.Budgets[2].Limit = 3
	if !reflect.DeepEqual(before, book.Snapshot()) {
		t.Fatal(book.Snapshot().Budgets)
	}
}

func TestReallocationConditions(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	q := AllocationRequest{Version: s.Version, Priority: "交際費", Start: s.Start, Reserve: yen(8)}
	first, e := s.previewAllocation(q, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		opening  int64
		expected string
		two      bool
	}{
		{48, "同額", false}, {38, "最新の配分でも", true}, {75, "日用品の総額", true},
	} {
		s.Opening = tc.opening
		r := Reply{Proposals: first.Proposals}
		if e := s.reallocate(&r, q); e != nil || r.Reallocated != tc.two || !strings.Contains(r.Text, tc.expected) {
			t.Fatal(e, r.Text)
		}
	}
	q.Reserve = nil
	r := Reply{Proposals: first.Proposals}
	if e := s.reallocate(&r, q); e != nil || r.Reallocated || !strings.Contains(r.Text, "新たに反映する配分案はありません") {
		t.Fatal(e, r.Text)
	}
	s.Facts = []Fact{{ID: "future", Category: "入金", Date: s.Start, Confidence: "estimated", Yen: yen(50)}}
	s.Opening = 40
	q.ExcludeEstimatedIncome = true
	r = Reply{Proposals: first.Proposals}
	if e := s.reallocate(&r, q); e != nil || !r.Reallocated || !strings.Contains(r.Text, "見込み入金を除いて") || !strings.Contains(r.Text, "最新の配分7円") {
		t.Fatal(e, r.Text)
	}
}
