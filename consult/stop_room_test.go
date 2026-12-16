package consult

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func stopRoomSample(t *testing.T) Snapshot {
	t.Helper()
	s := stopIncomeSample(t)
	s.Opening = 48
	s.Budgets = []Budget{
		{ID: "food", Category: "食費", Start: s.Start, End: "2032-01-14", Mode: "daily", Limit: 35, Spent: 4},
		{ID: "home", Category: "日用品", Start: s.Start, End: "2032-01-14", Mode: "dated", Payment: "2032-01-12", Limit: 10},
		{ID: "social", Category: "交際費", Start: s.Start, End: "2032-01-14", Mode: "dated", Payment: "2032-01-12", Limit: 15},
		{ID: "next", Category: "食費", Start: "2032-01-15", End: "2032-02-14", Mode: "daily", Limit: 2},
	}
	return s
}

func TestStopRoom(t *testing.T) {
	s := stopRoomSample(t)
	before := clone(s)
	var th Thread
	rev := uint64(0)
	ask := func(q string) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), s, rev, q, nil)
		if e != nil || !r.LocalPreview || len(r.Proposals) != 0 || r.roomID != "" || len(r.BudgetChecks) == 0 {
			t.Fatal(q, r, e)
		}
		rev = r.Revision
		return r
	}
	first := ask("動画とAudio 2を今月末で解約したら？")
	if !slices.Contains(first.SpendingChoices, "解約後の食費の日額は？") {
		t.Fatal(first)
	}
	food := ask("解約後の食費の日額は？")
	if len(food.Rooms) != 1 || !food.Rooms[0].Draft || food.Rooms[0].Remaining != 31 || !reflect.DeepEqual(food.Rooms[0].BudgetDaily, []DailyRate{{Start: s.Start, End: "2032-01-14", Days: 31, Yen: 1}}) || food.Rooms[0].CurrentTotal != 0 {
		t.Fatal(food)
	}
	home := ask("食費を維持して、日用品の上限は？")
	if len(home.Rooms) != 1 || home.Rooms[0].Maximum != 12 || home.Rooms[0].WithinBudget != 10 || !home.Rooms[0].Feasible {
		t.Fatal(home)
	}
	alt := ask(stopExclude)
	if len(alt.Rooms) != 1 || alt.Rooms[0].Category != "日用品" || alt.Rooms[0].MinimumTotal != 8 || alt.Rooms[0].CurrentTotal != 18 || alt.Rooms[0].Feasible || !alt.Rooms[0].Simulation.ExcludeEstimatedIncome {
		t.Fatal(alt)
	}
	social := ask("解約後の交際費の上限は？")
	if social.Rooms[0].MinimumTotal != 3 || !strings.Contains(social.Text, "見込み入金を除外") {
		t.Fatal(social)
	}
	food = ask("食費は１日いくら？")
	if food.Rooms[0].CurrentTotal != 18 || food.Rooms[0].WithinBudget != 13 {
		t.Fatal(food)
	}
	following := ask("解約後の2032-01-15の食費の日額は？")
	if following.Rooms[0].Start != "2032-01-15" || following.Rooms[0].CurrentTotal != 18 || len(following.Rooms[0].BudgetDaily) != 2 {
		t.Fatal(following)
	}
	restored := ask(stopInclude)
	if restored.Rooms[0].Start != "2032-01-15" || restored.Rooms[0].CurrentTotal != 0 {
		t.Fatal(restored)
	}
	if !reflect.DeepEqual(s, before) || strings.Contains(strings.Join(th.previous, ""), "Audio") {
		t.Fatal("保存値またはAI向け履歴が変化")
	}
	changed := s
	changed.Version = "new"
	if _, e := th.Discuss(t.Context(), changed, rev, "食費の日額は？", nil); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestStopRoomRequiresFood(t *testing.T) {
	for _, mode := range []string{"unknown", "missing"} {
		s := stopRoomSample(t)
		if mode == "missing" {
			s.Budgets = s.Budgets[1:]
		} else {
			s.Budgets[0].Mode = mode
		}
		var th Thread
		if _, e := th.Discuss(t.Context(), s, 0, "動画を今月末で解約したら？", nil); e != nil {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, "日用品の上限は？", nil)
		if e != nil || len(r.Rooms) != 0 || !strings.Contains(r.Text, "食費を確保できるか確認できません") {
			t.Fatal(e, r)
		}
	}
}

func TestStopRoomStep(t *testing.T) {
	s := stopRoomSample(t)
	stop := `{"Query":{"Kind":"recurring_stop","Start":"2031-12-31","End":"2032-04-14","Category":"動画"}}`
	step := `{"StopRoom":{"Version":"v","Category":"食費"}}`
	r, e := s.Discuss(t.Context(), "動画をやめると食事代はどうなる？", cardSteps(t, stop, step))
	if e != nil || len(r.Sources) != 2 || len(r.Rooms) != 1 || r.Rooms[0].CurrentTotal != 16 {
		t.Fatal(e, r)
	}
	for _, bad := range []string{strings.Replace(step, "食費", "趣味", 1), strings.Replace(step, "Version", "Save", 1), strings.Replace(step, "v", "old", 1)} {
		if _, e = s.Discuss(t.Context(), "確認", cardSteps(t, stop, bad)); e == nil {
			t.Fatal(bad)
		}
	}
	var th Thread
	if _, e = th.Discuss(t.Context(), s, 0, "動画を今月末で解約したら？", nil); e != nil {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "その仮定で食事代を日割りにして", func(_ context.Context, turn Turn) (string, error) {
		if !turn.StopAvailable || strings.Contains(strings.Join(turn.Previous, ""), "動画") {
			t.Fatal(turn)
		}
		return step, nil
	})
	if e != nil || len(r.Rooms) != 1 || r.Rooms[0].CurrentTotal != 16 {
		t.Fatal(r, e)
	}
	if _, e = s.Discuss(t.Context(), "確認", cardSteps(t, step)); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
}

func TestStopRoomOutOfWindow(t *testing.T) {
	for _, i := range []int{0, 1} {
		s := stopRoomSample(t)
		s.Budgets[i].Mode = "dated"
		s.Budgets[i].Payment = "2032-05-01"
		var th Thread
		if _, e := th.Discuss(t.Context(), s, 0, "動画を今月末で解約したら？", nil); e != nil {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, "解約後の日用品の上限は？", nil)
		if e != nil || len(r.Rooms) > 0 || r.Text == "" {
			t.Fatal(e, r)
		}
	}
}
