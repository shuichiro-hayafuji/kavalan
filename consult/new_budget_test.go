package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func newFoodStep(_ context.Context, t Turn) (string, error) {
	if len(t.History) == 0 {
		return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"食費","Mode":"rate","Start":"2032-02-15","Yen":11}]}}`, nil
	}
	return `{"Answer":"予算案の確認です。"}`, nil
}
func TestCreateBudgetAndAdopt(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-01-15", End: "2032-03-14", Anchor: 15, Opening: 100,
		Facts:   []Fact{{ID: "income", Category: "見本入金", Date: "2032-02-15", Yen: yen(80), Confidence: "estimated"}},
		Budgets: []Budget{{"food", "食費", "2032-01-15", "2032-02-14", 31, 0, "daily", ""}, {"social", "交際費", "2032-02-15", "2032-03-14", 9, 0, "dated", "2032-02-15"}}}
	backup := privateDir(t)
	book, err := OpenLocalBook(privateDir(t), backup, s)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	old := book.Snapshot()
	first, err := th.Discuss(t.Context(), old, 0, "未設定の食費を1日11円で試算", newFoodStep)
	if err != nil || len(first.Proposals) != 1 || first.Proposals[0].Result.Differences[0].After != 319 {
		t.Fatal(err)
	}
	second, err := th.Discuss(t.Context(), old, 1, "では１０円なら？", nil)
	if err != nil || len(second.Proposals) != 1 {
		t.Fatal(err)
	}
	c := second.Proposals[0].Result
	if c.Differences[0].After != 290 || c.Impact.Proposed.Total != 150 || c.Impact.WithoutIncome.Proposed.Total != 230 {
		t.Fatal(c.Impact)
	}
	third, err := th.Discuss(t.Context(), old, 2, "この案で見込み入金を除くと副業はいくら必要？", nil)
	if err != nil || len(third.Funding) != 1 || third.Funding[0].Proposed.Total != 230 || !reflect.DeepEqual(third.Proposals[0].Result, c) || !reflect.DeepEqual(book.Snapshot(), old) {
		t.Fatal(err, third.Text)
	}
	fourth, err := th.Discuss(t.Context(), old, 3, "9円なら？", nil)
	if err != nil || len(fourth.Funding) != 1 || fourth.Funding[0].Proposed.Total != 201 || !fourth.Funding[0].ExcludeEstimatedIncome {
		t.Fatal(err, fourth.Text)
	}
	fifth, err := th.Discuss(t.Context(), old, 4, "10円で", nil)
	if err != nil || len(fifth.Funding) != 1 || fifth.Funding[0].Proposed.Total != 230 {
		t.Fatal(err, fifth.Text)
	}
	choice := Choice{id, "v", "save", 1, 1}
	if _, err = book.Adopt(choice); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	choice.Revision = 5
	a, err := book.Adopt(choice)
	if err != nil || !reflect.DeepEqual(a.Current, c.Proposed) || a.Coverage.Total != 150 {
		t.Fatal(err, a.Coverage)
	}
	recovered := openTest(t, privateDir(t), backup)
	again, err := recovered.Adopt(choice)
	if err != nil || !reflect.DeepEqual(a, again) {
		t.Fatal(err)
	}
	state := recovered.Snapshot()
	if len(state.Budgets) != 3 || state.Budgets[2].Limit != 290 || state.Budgets[2].Mode != "daily" || !reflect.DeepEqual(state.Facts, s.Facts) || !reflect.DeepEqual(state.Budgets[:2], s.Budgets) {
		t.Fatal(state.Budgets)
	}
}

func TestNewBudgetConstraints(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-01-15", End: "2032-03-14", Anchor: 15, Opening: 100,
		Budgets: []Budget{{"food", "食費", "2032-01-17", "2032-01-19", 3, 0, "daily", ""}}}
	slots, e := s.Select(Query{"budget_slots", s.Start, s.End, "食費"})
	if e != nil || !reflect.DeepEqual(slots.Slots, []BudgetSlot{{Start: "2032-02-15", End: s.End}}) || len(slots.Budgets)+len(slots.Facts) != 0 {
		t.Fatal(slots, e)
	}
	valid := NewBudgetRow{Category: "食費", Start: "2032-02-15", Mode: "rate", Yen: yen(7)}
	for _, edit := range []func(*NewBudgetRow){
		func(r *NewBudgetRow) { r.Start = s.Start },
		func(r *NewBudgetRow) { r.Start = "2032-02-16" },
		func(r *NewBudgetRow) { r.Yen = nil },
		func(r *NewBudgetRow) { r.Yen = yen(-1) },
		func(r *NewBudgetRow) { r.Yen = yen(1000000000) },
		func(r *NewBudgetRow) { r.Payment = r.Start },
		func(r *NewBudgetRow) { r.Mode = "dated"; r.Payment = "2032-02-30" },
		func(r *NewBudgetRow) { r.Mode = "dated"; r.Payment = "2032-03-15" },
		func(r *NewBudgetRow) { r.Mode = "other" },
		func(r *NewBudgetRow) { r.Category = " 食費" },
	} {
		row := valid
		edit(&row)
		if _, err := s.newBudget(NewBudgetPreview{s.Version, []NewBudgetRow{row}}); !errors.Is(err, ErrChange) {
			t.Fatal(row, err)
		}
	}
	if _, err := s.newBudget(NewBudgetPreview{"stale", []NewBudgetRow{valid}}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	if _, err := s.newBudget(NewBudgetPreview{"v", []NewBudgetRow{valid, valid}}); !errors.Is(err, ErrChange) {
		t.Fatal(err)
	}
	rows := []NewBudgetRow{valid, {Category: "交際費", Start: valid.Start, Mode: "dated", Payment: valid.Start, Yen: yen(0)}, {Category: "日用品", Start: valid.Start, Mode: "dated", Payment: valid.Start, Yen: yen(15)}}
	th := new(Thread)
	first, err := th.Discuss(t.Context(), s, 0, "複数費目", func(_ context.Context, t Turn) (string, error) {
		if len(t.History) > 0 {
			return `{"Answer":"試算しました"}`, nil
		}
		data, _ := json.Marshal(map[string]any{"NewBudgetPreview": NewBudgetPreview{s.Version, rows}})
		return string(data), nil
	})
	if err != nil || len(first.Proposals) != 1 || len(first.Proposals[0].Result.Differences) != 3 || len(first.Proposals[0].Result.Impact.Payments) != 2 {
		t.Fatal(err)
	}
	next, err := th.Discuss(t.Context(), s, 1, "12円", nil)
	if err != nil || len(next.Proposals) != 0 || next.Text == "" {
		t.Fatal(err, next.Text)
	}
}
