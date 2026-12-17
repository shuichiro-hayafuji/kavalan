package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDraftRoomBoundary(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 390, Facts: []Fact{{ID: "pay", Category: "手当", Date: "2032-04-17", Yen: yen(80), Confidence: "estimated"}, {ID: "missing", Category: "未確認", Date: "", Yen: nil, Confidence: "unknown"}}}
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	var rev uint64
	ask := func(q string, next Next) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), book.Snapshot(), rev, q, next)
		if e != nil {
			t.Fatal(q, e)
		}
		rev = r.Revision
		return r
	}
	first := ask("3費目", budgetGroup)
	if len(first.DraftChoices) != 3 || !strings.Contains(strings.Join(first.DraftChoices, " "), "食費の日額は？") {
		t.Fatal(first.DraftChoices)
	}
	r := ask("食費を維持して、この案で交際費の上限は？", nil)
	if len(r.Rooms) != 1 || r.Rooms[0].Unknown.MissingAmount != 1 || len(r.Proposals) > 0 || len(r.DraftChoices) != 2 {
		t.Fatal(r.Text, r.DraftChoices)
	}
	a := r.Rooms[0]
	if !a.Draft || a.Maximum != 120 || a.WithinBudget != 90 || a.Boundary != s.End || a.WithoutIncome == nil || a.WithoutIncome.Maximum != 40 || a.WithoutIncome.CurrentTotal != 50 {
		t.Fatal(a)
	}
	if _, e := book.Adopt(Choice{id, "v", "hidden", rev, 1}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	r = ask("この上限で試算して", nil)
	if len(r.Proposals) != 0 || len(r.DraftChoices) != 2 {
		t.Fatal(r.Text)
	}
	r = ask(r.DraftChoices[1], nil)
	if len(r.Proposals) != 1 || len(r.Funding) != 1 || !r.Funding[0].ExcludeEstimatedIncome || r.Funding[0].Proposed.Total != 0 {
		t.Fatal(r.Text)
	}
	diffs := r.Proposals[0].Result.Differences
	if diffs[0].After != 300 || diffs[1].After != 50 || diffs[2].After != 40 || diffs[2].New.Payment != "2032-04-19" {
		t.Fatal(diffs)
	}
	r = ask("交際費を41円に", nil)
	if len(r.Funding) != 1 || r.Funding[0].Proposed.Total != 1 || len(r.Funding[0].Proposed.Deadlines) != 1 || r.Funding[0].Proposed.Deadlines[0].Date != a.WithoutIncome.Boundary {
		t.Fatal(r.Text)
	}
	r = ask("食費を1日2円に", nil)
	if len(r.Proposals) > 0 {
		t.Fatal(r.Text)
	}
	r = ask("日用品はいくらまで使える？", nil)
	if len(r.Rooms) != 1 || r.Rooms[0].Maximum != 129 || !reflect.DeepEqual(book.Snapshot(), s) {
		t.Fatal(r.Text)
	}
	r = ask("見込み入金を含む上限で試算して", nil)
	if len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[1].After != 129 {
		t.Fatal(r.Text)
	}
	if _, e := book.Adopt(Choice{id, "v", "save", rev, 1}); e != nil {
		t.Fatal(e)
	}
	if got := book.Snapshot(); len(got.Budgets) != 3 || !reflect.DeepEqual(got.Facts, s.Facts) {
		t.Fatal(got)
	}
}

func TestDraftRoomModelInfeasible(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 310}
	th := new(Thread)
	if _, e := th.Discuss(t.Context(), s, 0, "3費目", budgetGroup); e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "外食を交際費にしたらいくらまで？", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"DraftRoom":{"Version":"v","Category":"交際費"}}`, nil
		}
		return `{"Answer":"支出を抑えても不足が残ります。"}`, nil
	})
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].Feasible || r.Rooms[0].MinimumTotal != 40 || len(r.DraftChoices) > 0 || len(r.Proposals) > 0 || !strings.Contains(r.Text, "不足が残ります") {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, "この上限で試算して", nil)
	if e != nil || len(r.Proposals) != 0 {
		t.Fatal(r.Text, e)
	}
}

func TestDraftRoomRepeatedPeriods(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-06-14", Anchor: 15, Opening: 200}
	th := new(Thread)
	r, e := th.Discuss(t.Context(), s, 0, "2か月", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"日用品","Start":"2032-04-15","Mode":"daily","Yen":20},{"Category":"日用品","Start":"2032-05-15","Mode":"daily","Yen":40}]}}`, nil
		}
		return `{"Answer":"2か月です。"}`, nil
	})
	if e != nil || len(r.DraftChoices) != 2 {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "日用品の上限は？", nil)
	if e != nil || len(r.DraftChoices) != 2 || len(r.Rooms) > 0 {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 2, r.DraftChoices[1], nil)
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].Start != "2032-05-15" || r.Rooms[0].Maximum != 180 {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 3, "この上限で試算して", nil)
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[1].After != 180 {
		t.Fatal(e, r.Text)
	}
}

func TestDraftRoomModelRevision(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 400}
	th := new(Thread)
	if _, err := th.Discuss(t.Context(), s, 0, "3費目", budgetGroup); err != nil {
		t.Fatal(err)
	}
	r, e := th.Discuss(t.Context(), s, 1, "食費を維持して、交際費の上限は？", nil)
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].Maximum != 50 {
		t.Fatal(r.Text, e)
	}
	act := func(step string) Next {
		return func(_ context.Context, turn Turn) (string, error) {
			if len(turn.History) == 0 {
				return step, nil
			}
			return `{"Answer":"試算しました。"}`, nil
		}
	}
	for _, bad := range []string{
		`{"DraftRoom":{"Version":"old","Category":"日用品"}}`,
		`{"DraftRoom":{"Version":"v","Category":"日用品","Yen":30}}`,
		`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"食費","Yen":5}]}}`,
	} {
		if _, e := th.Discuss(t.Context(), s, 2, "ほかの調整案", act(bad)); e == nil {
			t.Fatal(bad)
		}
	}
	r, e = th.Discuss(t.Context(), s, 2, "それなら少し余裕を残して", act(`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"交際費","Yen":45}]}}`))
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[2].After != 45 {
		t.Fatal(r.Text, e)
	}
}
