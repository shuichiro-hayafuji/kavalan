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
		{ID: "pay", Category: "給与", Date: "2032-04-17", Yen: yen(80), Confidence: "estimated"},
		{ID: "bonus", Category: "賞与", Date: "2032-05-12", Yen: yen(25), Confidence: "estimated"},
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
		if len(delayed.DraftChoices) != 3 || !strings.Contains(strings.Join(delayed.DraftChoices, " "), "食費の日額は？") || !reflect.DeepEqual(initial.Proposals, delayed.Proposals) {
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

func TestRoomCardTrial(t *testing.T) {
	s := timingRoomFixture()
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
	ask("この案で日用品のうち30円を4月20日のカード引落に回すと、手数料2円", nil)
	f := ask("2032-04-17に副業手取り20円", nil)
	if len(f.Funding) != 1 || len(f.Funding[0].Moves) != 1 {
		t.Fatal(f.Text)
	}
	r := ask("この案で日用品の上限は？", nil)
	if len(r.Rooms) != 1 || len(r.Proposals) != 0 {
		t.Fatal(r.Text)
	}
	room := r.Rooms[0]
	if room.Reserved != 30 || room.Remaining != 20 || room.Maximum != 93 || room.WithinBudget != 20 || room.CurrentTotal != f.Funding[0].Proposed.Total || room.Simulation == nil || *room.Simulation.TrialNet != 20 {
		t.Fatal(room)
	}
	a := ask("この上限で試算して", nil)
	if len(a.Funding) != 1 || a.Funding[0].Proposed.Total != 0 || len(a.Funding[0].Moves) != 1 || a.Proposals[0].Result.Differences[1].After != 123 {
		t.Fatal(a.Text, a.Proposals)
	}
	if !reflect.DeepEqual(s, book.Snapshot()) {
		t.Fatal("changed before adoption")
	}
	if _, e := book.Adopt(Choice{id, s.Version, "save", rev, 1}); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(book.Snapshot().Facts, s.Facts) {
		t.Fatal("changed facts")
	}
}

func TestRoomFixedDebits(t *testing.T) {
	s := timingRoomFixture()
	s.Budgets = []Budget{
		{ID: "a", Category: "交際費", Start: s.Start, End: s.End, Mode: "dated", Payment: s.Start, Limit: 80, Spent: 10},
		{ID: "b", Category: "日用品", Start: s.Start, End: s.End, Mode: "dated", Payment: s.Start, Limit: 40},
	}
	opts := &fundingSelection{available: "2032-05-01", trial: yen(100), exclude: true, moves: []Deferral{{"a", "2032-04-18", 30, 2}, {"b", "2032-04-20", 20, 3}}}
	q := RoomRequest{s.Version, "a"}
	for _, opening := range []int64{50, 95} {
		s.Opening = opening
		before := clone(s)
		r, e := s.spendingLimit(q, opts)
		if e != nil || r.Remaining != 40 || r.Reserved != 30 || r.EstimatedIncomes != 0 || !reflect.DeepEqual(s, before) {
			t.Fatal(e, r)
		}
		if opening == 50 {
			if r.Feasible || r.MinimumTotal != 25 || r.Simulation.BeforeAvailable != 25 || r.Deadlines[0].Date != "2032-04-18" {
				t.Fatal(r)
			}
		} else {
			if !r.Feasible || r.Maximum != 20 || r.Boundary != "2032-04-20" {
				t.Fatal(r)
			}
			s.Budgets[0].Limit = 10 + r.Reserved + r.Maximum + 1
			f, e := s.funding(FundingRequest{Version: s.Version, AvailableFrom: opts.available, TrialNet: opts.trial, Moves: opts.moves, ExcludeEstimatedIncome: true}, false)
			if e != nil || f.Proposed.Total != 1 {
				t.Fatal(e, f.Proposed)
			}
		}
	}
	opts.exclude = false
	opts.trial = yen(80)
	opts.delays = []IncomeDelay{{FactID: "pay", Date: opts.available}}
	held, e := s.spendingLimit(q, opts)
	if e != nil || held.Simulation.HeldTrial == nil || held.Simulation.TrialNet != nil {
		t.Fatal(e, held)
	}
	opts.distinct = true
	distinct, e := s.spendingLimit(q, opts)
	if e != nil || distinct.Simulation.TrialNet == nil || distinct.Simulation.HeldTrial != nil {
		t.Fatal(e, distinct)
	}
}

func TestRoomTrialModelAndRelease(t *testing.T) {
	s := timingRoomFixture()
	var th Thread
	for i, q := range []string{"新規案", "この案で日用品のうち30円を4月20日のカード引落に回すと、手数料2円", "2032-04-17に副業手取り80円", "飲み代の限度を確認", "別の収入として再試算", "この案で交際費の上限は？", "カード払いを解除", "この案で日用品の上限は？", "仮の副業入金を解除"} {
		var model Next
		if i == 0 {
			model = budgetGroup
		}
		if i == 3 {
			model = func(_ context.Context, turn Turn) (string, error) {
				if len(turn.History) == 0 {
					return `{"DraftRoom":{"Version":"v","Category":"交際費"}}`, nil
				}
				if !strings.Contains(turn.History[0].Result, `"HeldTrial":80`) {
					t.Fatal(turn.History[0])
				}
				return `{"Answer":"仮入金は保留です。"}`, nil
			}
		}
		r, e := th.Discuss(t.Context(), s, uint64(i), q, model)
		if e != nil {
			t.Fatal(i, e)
		}
		switch i {
		case 3, 5, 7:
			if len(r.Rooms) != 1 || r.Rooms[0].Simulation == nil {
				t.Fatal(i, r.Text)
			}
			sim := r.Rooms[0].Simulation
			if (i == 3) != (sim.HeldTrial != nil) || (i == 7) != (len(sim.Moves) == 0) || i != 3 && sim.TrialNet == nil {
				t.Fatal(i, sim)
			}
		case 8:
			if len(r.Funding) != 1 || r.Funding[0].TrialNet != nil || len(r.Funding[0].Moves) != 0 {
				t.Fatal(i, r.Text)
			}
		}
	}
}
