package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func ordinaryRoomFixture() Snapshot {
	s := timingRoomFixture()
	s.Budgets = []Budget{
		{ID: "food", Category: "食費", Start: s.Start, End: s.End, Limit: 270, Mode: "daily"},
		{ID: "home", Category: "日用品", Start: s.Start, End: s.End, Limit: 50, Mode: "dated", Payment: s.Start},
		{ID: "social", Category: "交際費", Start: s.Start, End: s.End, Limit: 99, Spent: 5, Mode: "dated", Payment: "2032-04-19"},
	}
	return s
}

func ordinaryFood(_ context.Context, turn Turn) (string, error) {
	if len(turn.History) == 0 {
		return `{"DailyPreview":{"Version":"v","BudgetID":"food","Yen":10}}`, nil
	}
	return `{"Answer":"未保存の試算です。"}`, nil
}

func TestOrdinaryDraftRoom(t *testing.T) {
	for _, exclude := range []bool{true, false} {
		s := ordinaryRoomFixture()
		book, e := NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		id, _ := book.StartThread()
		th, _ := book.thread(id)
		var rev uint64
		ask := func(q string, model Next) Reply {
			t.Helper()
			r, e := th.Discuss(t.Context(), s, rev, q, model)
			if e != nil {
				t.Fatal(q, e)
			}
			rev = r.Revision
			return r
		}
		initial := ask("食費を1日10円に", ordinaryFood)
		if len(initial.DraftChoices) != 3 {
			t.Fatal(initial.DraftChoices)
		}
		food := ask("この案で食費の日額は？", nil)
		if len(food.Rooms) != 1 || food.Rooms[0].BudgetDaily[0].Yen != 10 || food.Rooms[0].WithoutIncome == nil || food.Rooms[0].WithoutIncome.CurrentTotal != 54 || len(food.Proposals) != 0 || food.roomID != "" {
			t.Fatal(food.Text)
		}
		r := ask("この案で2032-04-15の交際費の上限は？", nil)
		if len(r.Rooms) != 1 || r.Rooms[0].Maximum != 145 || r.Rooms[0].WithoutIncome.Maximum != 40 || len(r.DraftChoices) != 2 {
			t.Fatal(r.Text)
		}
		if _, e := book.Adopt(Choice{id, s.Version, "hidden", rev, 1}); !errors.Is(e, ErrChange) {
			t.Fatal(e)
		}
		prompt := ask("この上限で試算して", nil)
		if len(prompt.Proposals) != 0 || len(prompt.DraftChoices) != 2 {
			t.Fatal(prompt.Text)
		}
		idx := 0
		want := int64(150)
		if exclude {
			idx = 1
			want = 45
		}
		revised := ask(prompt.DraftChoices[idx], nil)
		if len(revised.Proposals) != 1 || len(revised.Funding) != 1 || revised.Funding[0].ExcludeEstimatedIncome != exclude || revised.Funding[0].Proposed.Total != 0 {
			t.Fatal(revised.Text)
		}
		c := revised.Proposals[0].Result
		if c.Daily == nil || c.Daily.Yen != 10 || len(c.Differences) != 2 || c.Differences[0].After != 300 || c.Differences[1].After != want {
			t.Fatal(c.Differences)
		}
		if !reflect.DeepEqual(s, book.Snapshot()) {
			t.Fatal("unexpected write")
		}
		if _, e := book.Adopt(Choice{id, s.Version, "save", rev, 1}); e != nil {
			t.Fatal(e)
		}
		saved := book.Snapshot()
		if saved.Budgets[0].Limit != 300 || saved.Budgets[2].Limit != want || saved.Budgets[2].Spent != 5 || !reflect.DeepEqual(saved.Facts, s.Facts) {
			t.Fatal(saved.Budgets)
		}
	}
}

func TestOrdinaryDraftRoomModel(t *testing.T) {
	s := ordinaryRoomFixture()
	s.Opening = 330
	var th Thread
	if _, e := th.Discuss(t.Context(), s, 0, "食費", ordinaryFood); e != nil {
		t.Fatal(e)
	}
	model := func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"DraftRoom":{"Version":"v","Category":"交際費"}}`, nil
		}
		if !strings.Contains(turn.History[0].Result, `"WithoutIncome":{"Feasible":false`) {
			t.Fatal(turn.History)
		}
		return `{"Answer":"試算を確認しました。"}`, nil
	}
	r, e := th.Discuss(t.Context(), s, 1, "飲みに行ける額", model)
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].WithoutIncome.MinimumTotal != 20 || len(r.DraftChoices) != 1 {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 2, "見込み入金を除いた上限で試算して", nil)
	if e != nil || len(r.Proposals) != 0 || !strings.Contains(r.Text, "上限はありません") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 3, "見込み入金を含む上限で試算して", nil)
	if e != nil || len(r.Proposals) != 1 || r.Funding[0].Proposed.Total != 0 {
		t.Fatal(e, r.Text)
	}
}

func TestOrdinaryDraftRoomNoEstimates(t *testing.T) {
	s := ordinaryRoomFixture()
	s.Facts = nil
	var th Thread
	for i, q := range []string{"食費", "この案で日用品の上限は？"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, ordinaryFood)
		if e != nil {
			t.Fatal(e)
		}
		if i == 1 && (len(r.Rooms) != 1 || r.Rooms[0].Feasible || r.Rooms[0].MinimumTotal != 4 || len(r.DraftChoices) != 0) {
			t.Fatal(r.Text)
		}
	}
}
