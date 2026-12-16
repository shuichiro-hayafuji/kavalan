package consult

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestAllocationAdopt(t *testing.T) {
	s := stopRoomSample(t)
	s.Opening = 41
	s.Facts = nil
	s.Budgets[1].Spent = 4
	s.Budgets[2].Spent = 2
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, e := book.StartThread()
	if e != nil {
		t.Fatal(e)
	}
	th, _ := book.thread(id)
	ask := func(q string) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), book.Snapshot(), th.revision, q, nil)
		if e != nil || !r.LocalPreview {
			t.Fatal(e, r.Text)
		}
		return r
	}
	r := ask("日用品に3円確保")
	if !slices.Contains(r.SpendingChoices, compareAllocation) || len(r.Proposals) != 0 {
		t.Fatal(r.Text)
	}
	c := Choice{id, s.Version, "adopt", r.Revision, 1}
	if _, e := book.Adopt(c); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	r = ask(compareAllocation)
	if len(r.Proposals) != 1 || len(r.Sources) != 2 || !reflect.DeepEqual(s, book.Snapshot()) {
		t.Fatal(r.Text)
	}
	result := r.Proposals[0].Result
	rows := result.Differences
	if len(rows) != 2 || rows[0].ID != "home" || rows[0].After != 7 || rows[1].ID != "social" || rows[1].After != 7 || result.Impact.Proposed.Total != 0 {
		t.Fatal(rows, result.Impact)
	}
	c.Revision = r.Revision
	ask("4円なら？")
	if _, e := book.Adopt(c); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	r = ask(compareAllocation)
	c.Revision = r.Revision
	// 呼び出し側が表示用の差分を変えても保存内容は変わらない。
	r.Proposals[0].Result.Differences[0].After = 90
	a, e := book.Adopt(c)
	if e != nil || a.Coverage.Total != 0 || a.Version == s.Version {
		t.Fatal(e, a.Coverage)
	}
	s.Version = a.Version
	s.Budgets[1].Limit = 8
	s.Budgets[2].Limit = 6
	if !reflect.DeepEqual(s, book.Snapshot()) {
		t.Fatal(book.Snapshot().Budgets)
	}
	again, e := book.Adopt(c)
	if e != nil || a.Version != again.Version {
		t.Fatal(e)
	}
}

func TestAllocationAdoptKeepsFacts(t *testing.T) {
	s := stopRoomSample(t)
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	var r Reply
	for _, q := range []string{"動画とAudio 2を今月末で解約したら？", stopExclude, "日用品に3円確保", compareAllocation} {
		r, e = th.Discuss(t.Context(), book.Snapshot(), th.revision, q, nil)
		if e != nil {
			t.Fatal(e)
		}
	}
	if !strings.Contains(r.Text, "登録済みの入出金") || len(r.Proposals) != 1 || strings.Contains(r.Text, "動画") {
		t.Fatal(r.Text)
	}
	a, e := book.Adopt(Choice{id, s.Version, "adopt", r.Revision, 1})
	if e != nil || a.Coverage != r.Proposals[0].Result.Impact.Proposed || a.Coverage.Total == 0 {
		t.Fatal(e, a.Coverage)
	}
	s.Budgets[1].Limit = 3
	s.Budgets[2].Limit = 4
	s.Version = a.Version
	if !reflect.DeepEqual(s, book.Snapshot()) {
		t.Fatal(book.Snapshot().Budgets)
	}
}

func TestAllocationComparisonGuards(t *testing.T) {
	s := stopRoomSample(t)
	s.Facts = nil
	s.Opening = 100
	s.Budgets[1].Spent = 20
	var th Thread
	for _, q := range []string{compareAllocation, "日用品と交際費の配分は？", compareAllocation, "交際費に2円確保", compareAllocation} {
		r, e := th.Discuss(t.Context(), s, th.revision, q, nil)
		if e != nil {
			t.Fatal(e)
		}
		if th.revision < 4 && (slices.Contains(r.SpendingChoices, compareAllocation) || len(r.Proposals) > 0) {
			t.Fatal(r.Text)
		}
		if th.revision == 5 && (len(r.Proposals) != 1 || len(r.Proposals[0].Result.Differences) != 1 || r.Proposals[0].Result.Differences[0].ID != "social") {
			t.Fatal(r.Text)
		}
	}
	called := false
	_, _ = th.Discuss(t.Context(), s, th.revision, "別の費目の話", func(_ context.Context, turn Turn) (string, error) {
		called = true
		if strings.Contains(strings.Join(turn.Previous, ""), "social") {
			t.Fatal(turn.Previous)
		}
		return "", ErrModel
	})
	if !called {
		t.Fatal("履歴未確認")
	}
}

func TestAllocationAfterFactChange(t *testing.T) {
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
	debit := Fact{ID: "bill", Category: "臨時", Date: s.Start, Yen: yen(-3), Confidence: "confirmed"}
	draft, e := book.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{{Fact: debit, Evidence: Evidence{Source: "test"}, Select: true}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = book.Import(ConfirmImport{draft.ID, draft.Version, "import"}); e != nil {
		t.Fatal(e)
	}
	before := book.Snapshot()
	if _, e = book.Adopt(c); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	updated, e := book.recheck(c)
	if e != nil || len(updated.Reply.Proposals) != 2 || !updated.Reply.Reallocated || updated.Reply.Proposals[0].Result.Impact.Proposed.Total != 3 || updated.Reply.Proposals[1].Result.Impact.Proposed.Total != 0 || !reflect.DeepEqual(book.Snapshot(), before) {
		t.Fatal(e, updated.Reply.Text)
	}
	fresh, e := book.thread(updated.ThreadID)
	if e != nil || strings.Contains(strings.Join(modelHistory(fresh.previous), ""), "social") {
		t.Fatal(e)
	}
	a, e := book.Adopt(Choice{updated.ThreadID, before.Version, "apply-again", updated.Reply.Revision, 1})
	if e != nil || a.Coverage.Total != 3 || !reflect.DeepEqual(book.Snapshot().Facts, before.Facts) {
		t.Fatal(e, a.Coverage)
	}
}
