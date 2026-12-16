package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func offsetAfterIncome(t *testing.T, s Snapshot, income int64) (*Book, refreshedProposal) {
	t.Helper()
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	model := func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"DailyPreview":{"Version":"v","BudgetID":"food","Yen":10,"OffsetBudgetID":"social"}}`, nil
		}
		return `{"Answer":"見本"}`, nil
	}
	if _, e = th.Discuss(t.Context(), s, 0, "食費を維持して交際費で調整", model); e != nil {
		t.Fatal(e)
	}
	row := s.Facts[0]
	row.Yen = yen(income)
	rev, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: row, Select: true, Evidence: Evidence{Source: "訂正"}}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{rev.ID, s.Version, "correct"}); e != nil {
		t.Fatal(e)
	}
	r, e := b.recheck(Choice{id, s.Version, "old", 1, 1})
	if e != nil {
		t.Fatal(e)
	}
	return b, r
}

func TestRecheckOffsetSelect(t *testing.T) {
	for _, tt := range []struct {
		before, after, oldCut, newCut int64
		restore                       bool
	}{
		{10, 80, 19, 0, false}, {80, 10, 0, 19, false}, {10, 20, 19, 9, true}, {20, 10, 9, 19, false},
	} {
		s := ordinaryRoomFixture()
		s.Facts[0].Yen = yen(tt.before)
		b, ref := offsetAfterIncome(t, s, tt.after)
		current := b.Snapshot()
		if ref.Reply.DraftChoices[0] != adjustOffset {
			t.Fatal(ref.Reply.Text)
		}
		th, _ := b.thread(ref.ThreadID)
		change := func(rev uint64, label string, want int64) Reply {
			t.Helper()
			r, e := th.Discuss(t.Context(), current, rev, label, nil)
			if e != nil || !r.Rechecked || !r.LocalPreview || len(r.Proposals) != 1 {
				t.Fatal(e, r.Text)
			}
			d := r.Proposals[0].Result.Daily
			if d == nil || d.Offset == nil || d.Offset.Reduction != want || d.Yen != 10 || d.Limit != 300 || !reflect.DeepEqual(current, b.Snapshot()) {
				t.Fatal(d)
			}
			return r
		}
		r := change(1, adjustOffset, tt.newCut)
		if r.DraftChoices[0] != restoreOffset {
			t.Fatal(r.DraftChoices)
		}
		if _, e := b.Adopt(Choice{ref.ThreadID, current.Version, "stale", 1, 1}); !errors.Is(e, ErrStale) {
			t.Fatal(e)
		}
		if _, e := th.Discuss(t.Context(), current, 2, adjustOffset, nil); !errors.Is(e, ErrStep) {
			t.Fatal(e)
		}
		r = change(2, restoreOffset, tt.oldCut)
		want := tt.oldCut
		if !tt.restore {
			r = change(3, adjustOffset, tt.newCut)
			want = tt.newCut
		}
		saved, e := b.Adopt(Choice{ref.ThreadID, current.Version, "save", r.Revision, 1})
		if e != nil {
			t.Fatal(e)
		}
		now := b.Snapshot()
		if now.Budgets[0].Limit != 300 || now.Budgets[2].Limit != 99-want || now.Budgets[2].Spent != 5 || !reflect.DeepEqual(now.Facts, current.Facts) || !reflect.DeepEqual(saved.Current.Forecast.Days, r.Proposals[0].Result.Proposed.Forecast.Days) {
			t.Fatal(now.Budgets)
		}
	}
}

func TestRecheckOffsetUnavailable(t *testing.T) {
	s := ordinaryRoomFixture()
	b, ref := offsetAfterIncome(t, s, 75)
	if strings.Contains(strings.Join(ref.Reply.DraftChoices, " "), adjustOffset) {
		t.Fatal(ref.Reply.DraftChoices)
	}
	th, _ := b.thread(ref.ThreadID)
	if _, e := th.Discuss(t.Context(), b.Snapshot(), 1, adjustOffset, nil); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
	s.Facts[0].Yen = yen(10)
	s.Budgets[0].Limit = 300
	b, ref = offsetAfterIncome(t, s, 80)
	th, _ = b.thread(ref.ThreadID)
	r, e := th.Discuss(t.Context(), b.Snapshot(), 1, adjustOffset, nil)
	if e != nil || len(r.Proposals) != 0 || !strings.Contains(r.Text, "変更は不要") {
		t.Fatal(r.Text, e)
	}
	if _, e = b.Adopt(Choice{ref.ThreadID, r.Version, "none", 2, 1}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), b.Snapshot(), 2, restoreOffset, nil)
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Daily.Offset.Reduction != 19 {
		t.Fatal(r.Text, e)
	}
	if _, e = th.Discuss(t.Context(), b.Snapshot(), 3, "この案で食費の日額は？", nil); e != nil {
		t.Fatal(e)
	}
	if _, e = th.Discuss(t.Context(), b.Snapshot(), 4, adjustOffset, nil); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
}

func TestRecheckOffsetEarlyGap(t *testing.T) {
	s := ordinaryRoomFixture()
	s.Opening = 40
	s.Facts[0].Yen = yen(500)
	b, ref := offsetAfterIncome(t, s, 300)
	th, _ := b.thread(ref.ThreadID)
	r, e := th.Discuss(t.Context(), b.Snapshot(), 1, adjustOffset, nil)
	if e != nil || len(r.Proposals) != 1 || !strings.Contains(r.Text, "支払いより前の不足30円") {
		t.Fatal(e, r.Text)
	}
	c := r.Proposals[0].Result
	if c.Daily.Offset.Reduction != 49 || c.Impact.Proposed.Total != 30 || c.Impact.Proposed.FirstDeadline != s.Start {
		t.Fatal(c.Daily.Offset, c.Impact.Proposed)
	}
}
