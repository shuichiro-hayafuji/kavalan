package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func timingRoomFixture() Snapshot {
	return Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 390, Facts: []Fact{
		{"pay", "給与", "2032-04-17", yen(80), "estimated"},
		{"bonus", "賞与", "2032-05-12", yen(25), "estimated"},
	}}
}

func TestTimedDraftRoom(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		s := timingRoomFixture()
		if !fresh {
			s.Budgets = []Budget{
				{ID: "food", Category: "食費", Start: s.Start, End: s.End, Limit: 270, Mode: "daily"},
				{ID: "home", Category: "日用品", Start: s.Start, End: s.End, Limit: 50, Mode: "dated", Payment: s.Start},
				{ID: "social", Category: "交際費", Start: s.Start, End: s.End, Limit: 99, Spent: 5, Mode: "dated", Payment: "2032-04-19"},
			}
		}
		book, e := NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		id, _ := book.StartThread()
		th, _ := book.thread(id)
		var rev uint64
		ask := func(q string, next Next) Reply {
			t.Helper()
			r, e := th.Discuss(t.Context(), s, rev, q, next)
			if e != nil {
				t.Fatal(fresh, q, e)
			}
			rev = r.Revision
			return r
		}
		model := budgetGroup
		if !fresh {
			model = func(_ context.Context, turn Turn) (string, error) {
				if len(turn.History) == 0 {
					return `{"DailyPreview":{"Version":"v","BudgetID":"food","Yen":10}}`, nil
				}
				return `{"Answer":"変更案"}`, nil
			}
		}
		initial := ask("食費を変更", model)
		delayed := ask("4月17日の給与を5月10日に延期", nil)
		if len(delayed.DraftChoices) != 2 || !reflect.DeepEqual(initial.Proposals, delayed.Proposals) {
			t.Fatal(delayed.Text)
		}
		ask("5月12日の賞与を除外", nil)
		r := ask("食費を維持して、この案で交際費の上限は？", nil)
		if len(r.Rooms) != 1 || len(r.Proposals) != 0 || len(r.DraftChoices) != 2 {
			t.Fatal(r.Text, r.DraftChoices)
		}
		room := r.Rooms[0]
		if room.Maximum != 90 || room.Boundary != "2032-05-09" || room.EstimatedIncomes != 1 || len(room.Delays) != 2 || room.WithoutIncome != nil || !room.Draft {
			t.Fatal(room)
		}
		if _, e := book.Adopt(Choice{id, s.Version, "hidden", rev, 1}); !errors.Is(e, ErrChange) {
			t.Fatal(e)
		}
		r = ask("入金の仮定を解除", nil)
		if len(r.Funding) != 1 || len(r.Funding[0].Delays) > 0 || !reflect.DeepEqual(initial.Proposals, r.Proposals) {
			t.Fatal(r.Text)
		}
		ask("4月17日の給与を5月10日に延期", nil)
		r = ask("交際費はいくらまで使える？", nil)
		if len(r.Rooms) != 1 || r.Rooms[0].Maximum != 90 {
			t.Fatal(r.Text)
		}
		r = ask("この上限で試算して", nil)
		if len(r.Proposals) != 1 || len(r.Funding) != 1 || r.Funding[0].Proposed.Total != 0 || len(r.Funding[0].Delays) != 1 {
			t.Fatal(r.Text)
		}
		diff := r.Proposals[0].Result.Differences
		if diff[0].After != 300 || diff[len(diff)-1].After != 90+room.Spent {
			t.Fatal(diff)
		}
		if !fresh && r.Proposals[0].Result.Daily.Yen != 10 {
			t.Fatal("daily")
		}
		if !reflect.DeepEqual(book.Snapshot(), s) {
			t.Fatal("changed before adoption")
		}
		if _, e := book.Adopt(Choice{id, s.Version, "save", rev, 1}); e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(book.Snapshot().Facts, s.Facts) {
			t.Fatal("changed income")
		}
	}
}

func TestTimedRoomModelAndMinimum(t *testing.T) {
	s := timingRoomFixture()
	s.Opening = 300
	var th Thread
	if _, e := th.Discuss(t.Context(), s, 0, "案", budgetGroup); e != nil {
		t.Fatal(e)
	}
	if _, e := th.Discuss(t.Context(), s, 1, "4月17日の給与を除外", nil); e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 2, "飲み代を減らす場合", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"DraftRoom":{"Version":"v","Category":"交際費"}}`, nil
		}
		if !strings.Contains(turn.History[0].Result, `"Exclude":true`) {
			t.Fatal(turn.History[0].Result)
		}
		return `{"Answer":"不足します"}`, nil
	})
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].Feasible || r.Rooms[0].MinimumTotal != 25 || len(r.DraftChoices) != 1 {
		t.Fatal(e, r.Text, r.Rooms)
	}
	r, e = th.Discuss(t.Context(), s, 3, "この上限で試算して", nil)
	if e != nil || len(r.Proposals) != 0 {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 4, "入金の仮定を解除", nil)
	if e != nil || len(r.Proposals) != 1 || len(r.Funding[0].Delays) != 0 {
		t.Fatal(e, r.Text)
	}
}

func TestTimedRoomRetainsRevisedAmount(t *testing.T) {
	s := timingRoomFixture()
	var th Thread
	for i, q := range []string{"新規案", "4月17日の給与を除外", "交際費の上限は？", "日用品を45円に", "入金の仮定を解除"} {
		var next Next
		if i == 0 {
			next = budgetGroup
		}
		r, e := th.Discuss(t.Context(), s, uint64(i), q, next)
		if e != nil {
			t.Fatal(i, e)
		}
		if i >= 3 && (len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[1].After != 45) {
			t.Fatal(i, r.Text)
		}
	}
}

func TestTimedRoomWithAlternatives(t *testing.T) {
	s := timingRoomFixture()
	var th Thread
	for i, q := range []string{"2案", "4月17日の給与を除外", "この案で交際費の上限は？", "2案目", "交際費の上限は？"} {
		var next Next
		if i == 0 {
			next = func(_ context.Context, t Turn) (string, error) {
				if len(t.History) == 1 {
					return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"交際費","Start":"2032-04-15","Mode":"daily","Yen":90}]}}`, nil
				}
				return budgetGroup(context.Background(), t)
			}
		}
		r, e := th.Discuss(t.Context(), s, uint64(i), q, next)
		if e != nil {
			t.Fatal(i, e)
		}
		if i == 2 && (len(r.Rooms) > 0 || len(r.DraftChoices) != 2) {
			t.Fatal(r.Text)
		}
		if i == 4 && (len(r.Rooms) != 1 || len(r.Rooms[0].Delays) != 1 || r.Rooms[0].Limit != 90) {
			t.Fatal(r.Text)
		}
	}
}
