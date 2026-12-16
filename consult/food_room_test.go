package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestFoodDailyConditions(t *testing.T) {
	s := timingRoomFixture()
	s.Opening = 350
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
	ask("新規案", budgetGroup)
	ask("4月17日の給与を5月10日に延期", nil)
	ask("この案で日用品のうち30円を4月20日のカード引落に回すと、手数料2円", nil)
	f := ask("2032-04-17に副業手取り20円", nil)
	if len(f.Funding) != 1 || f.Funding[0].Proposed.Total != 22 {
		t.Fatal(f.Text)
	}
	r := ask("食費を維持して、この案で食費は１日いくらまで使える？", nil)
	if len(r.Rooms) != 1 || len(r.Proposals) != 0 || r.roomID != "" || strings.Contains(strings.Join(r.DraftChoices, " "), "この上限で試算") {
		t.Fatal(r.Text, r.DraftChoices)
	}
	room := r.Rooms[0]
	want := []DailyRate{{Start: "2032-04-15", End: "2032-04-17", Days: 3, Yen: 10}, {Start: "2032-04-18", End: "2032-05-14", Days: 27, Yen: 9}}
	if !reflect.DeepEqual(room.WithinDaily, want) || room.CurrentTotal != 22 || room.Boundary != "2032-05-09" || room.WithinBudget != 273 || len(room.BudgetDaily) != 1 || room.BudgetDaily[0].Yen != 10 {
		t.Fatal(room)
	}
	if _, e := book.Adopt(Choice{id, s.Version, "hidden", rev, 1}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	m := ask("食事に回せる額は", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"DraftRoom":{"Version":"v","Category":"食費"}}`, nil
		}
		if !strings.Contains(turn.History[0].Result, `"WithinBudget":273`) {
			t.Fatal(turn.History)
		}
		return `{"Answer":"日額を確認しました。"}`, nil
	})
	if !reflect.DeepEqual(m.Rooms, r.Rooms) {
		t.Fatal(m.Text)
	}
	other := ask("この案で2032-04-15の交際費の上限は？", nil)
	if len(other.Rooms) != 1 || other.Rooms[0].Maximum != 68 {
		t.Fatal(other.Text, other.Rooms)
	}
	a := ask("この上限で試算して", nil)
	if len(a.Funding) != 1 || a.Funding[0].Proposed.Total != 0 || a.Proposals[0].Result.Differences[0].After != 300 || !reflect.DeepEqual(book.Snapshot(), s) {
		t.Fatal(a.Text)
	}
}

func TestFoodDailyRemaining(t *testing.T) {
	s := timingRoomFixture()
	s.ForecastStart = "2032-05-12"
	s.AsOf = "2032-05-12T10:00:00+09:00"
	s.BalanceSource = "テスト"
	s.Facts = nil
	s.Budgets = []Budget{
		{ID: "meal", Category: "食費", Mode: "daily", Start: s.Start, End: s.End, Limit: 100, Spent: 92},
		{ID: "home", Category: "日用品", Mode: "dated", Start: s.Start, End: s.End, Payment: s.Start, Limit: 10},
	}
	s.Opening = 14
	var th Thread
	model := func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"Preview":{"Version":"v","Changes":[{"ID":"home","Limit":12}]}}`, nil
		}
		return `{"Answer":"試算しました。"}`, nil
	}
	for i, q := range []string{"日用品", "2032-05-14に副業手取り4円", "この案で食費の日額は？"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, model)
		if e != nil {
			t.Fatal(i, e)
		}
		if i == 2 {
			if len(r.Rooms) != 1 {
				t.Fatal(r.Text)
			}
			room := r.Rooms[0]
			if room.Remaining != 8 || room.BudgetDaily[0].Days != 2 || room.BudgetDaily[0].Yen != 3 || room.WithinBudget != 3 || room.WithinDaily[0].Yen != 1 || room.CurrentTotal != 4 {
				t.Fatal(room)
			}
		}
	}
}

func TestFoodDailyNoRoom(t *testing.T) {
	s := timingRoomFixture()
	s.Opening = 0
	var th Thread
	if _, e := th.Discuss(t.Context(), s, 0, "予算", budgetGroup); e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "食費は一日いくら？", nil)
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].Feasible || r.Rooms[0].MinimumTotal != 60 || !strings.Contains(r.Text, "60円不足") || len(r.Proposals) > 0 {
		t.Fatal(e, r.Text)
	}
}

func TestFoodDailySelectPeriod(t *testing.T) {
	s := timingRoomFixture()
	s.End = "2032-06-14"
	var th Thread
	model := func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"食費","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-20","Yen":30},{"Category":"食費","Start":"2032-05-15","Mode":"daily","Yen":63}]}}`, nil
		}
		return `{"Answer":"2期間の案です。"}`, nil
	}
	a, e := th.Discuss(t.Context(), s, 0, "来月まで", model)
	if e != nil || len(a.DraftChoices) != 1 || a.DraftChoices[0] != "この案で2032-05-15の食費の日額は？" {
		t.Fatal(e, a.DraftChoices)
	}
	r, e := th.Discuss(t.Context(), s, 1, "食費の日額は？", nil)
	if e != nil || len(r.Rooms) != 0 || len(r.DraftChoices) != 2 {
		t.Fatal(e, r.Text)
	}
	first, e := th.Discuss(t.Context(), s, 2, r.DraftChoices[0], nil)
	if e != nil || !strings.Contains(first.Text, "日額には換算していません") || first.roomID != "" {
		t.Fatal(e, first.Text)
	}
	second, e := th.Discuss(t.Context(), s, 3, a.DraftChoices[0], nil)
	if e != nil || len(second.Rooms) != 1 || second.Rooms[0].BudgetDaily[0].Yen != 3 || second.Rooms[0].BudgetDaily[1].Days != 30 || second.roomID != "" {
		t.Fatal(e, second.Text)
	}
}
