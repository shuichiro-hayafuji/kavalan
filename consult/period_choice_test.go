package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func choiceModel(rows []RepeatedBudgetRow) Next {
	return func(_ context.Context, t Turn) (string, error) {
		op := map[string]any{}
		if i := len(t.History); i < len(rows) {
			op["Query"] = Query{"budget_slots", t.Start, t.End, rows[i].Category}
		} else {
			op["ChooseBudgetPeriods"] = ChooseBudgetPeriods{t.Version, rows}
		}
		b, e := json.Marshal(op)
		return string(b), e
	}
}

func TestSixPeriodChoice(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-06-14", Anchor: 15, Opening: 1000, Facts: []Fact{{ID: "in", Category: "受取", Date: "2032-02-28", Yen: yen(2), Confidence: "confirmed"}}}
	rows := []RepeatedBudgetRow{{Category: "食費", Mode: "rate", Yen: yen(3)}, {Category: "日用品", Mode: "dated", Yen: yen(7)}, {Category: "交際費", Mode: "dated", Yen: yen(9)}, {Category: "趣味", Mode: "daily", Yen: yen(20)}, {Category: "予備", Mode: "daily", Yen: yen(0)}}
	backup := privateDir(t)
	b, e := OpenLocalBook(privateDir(t), backup, s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "未設定の予算", choiceModel(rows))
	if e != nil || len(r.DraftChoices) != 7 || len(r.Proposals) > 0 || len(r.Sources) != 5 {
		t.Fatal(e, r.Text)
	}
	if _, e = b.Adopt(Choice{id, "v", "hidden", 1, 1}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	newer := s
	newer.Version = "updated"
	if _, e = th.Discuss(t.Context(), newer, 1, "全部", nil); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 1, r.DraftChoices[0], nil)
	if e != nil || !r.LocalPreview || len(r.Proposals) != 1 || len(r.BudgetChecks) != 2 || len(r.BudgetChecks[1].Gaps) != 0 {
		t.Fatal(e, r.Text)
	}
	result := r.Proposals[0].Result
	if len(result.Differences) != 30 || len(result.Impact.Payments) != 12 {
		t.Fatal(len(result.Differences))
	}
	for i, days := range []int64{31, 31, 29, 31, 30, 31} {
		d := result.Differences[i*5 : i*5+5]
		if d[0].After != days*3 || d[1].New.Payment != d[0].Start || d[2].New.Payment != d[0].Start || d[3].After != 20 || d[4].After != 0 {
			t.Fatal(i, d)
		}
	}
	if len(b.Snapshot().Budgets) != 0 {
		t.Fatal("試算中に予算が変わりました")
	}
	r, e = th.Discuss(t.Context(), s, 2, "この案だと副業はいくら必要？", nil)
	if e != nil || len(r.Funding) != 1 || len(r.Proposals) != 1 {
		t.Fatal(e, r.Text)
	}
	token := Choice{id, "v", "six", 3, 1}
	saved, e := b.Adopt(token)
	if e != nil || len(saved.Differences) != 30 || !reflect.DeepEqual(result.Proposed.Forecast.Days, saved.Current.Forecast.Days) {
		t.Fatal(e)
	}
	restored := openTest(t, privateDir(t), backup)
	again, e := restored.Adopt(token)
	if e != nil || saved.Version != again.Version || len(restored.Snapshot().Budgets) != 30 || !reflect.DeepEqual(restored.Snapshot().Facts, s.Facts) {
		t.Fatal(e)
	}
}

func TestPeriodChoicePartialAndReset(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-07-14", Anchor: 15, Opening: 400, Budgets: []Budget{{"old", "食費", "2032-04-20", "2032-04-24", 12, 0, "daily", ""}}}
	th := new(Thread)
	next := choiceModel([]RepeatedBudgetRow{{Category: "食費", Mode: "rate", Yen: yen(1)}, {Category: "日用品", Mode: "dated", Yen: yen(7)}})
	r, e := th.Discuss(t.Context(), s, 0, "月を選ぶ", next)
	if e != nil || len(r.DraftChoices) != 4 || strings.Contains(strings.Join(r.DraftChoices, " "), "2032-04-15") {
		t.Fatal(r.DraftChoices, e)
	}
	for _, q := range []string{"4月15日", "2032-05-15、５月１５日", "3月15日、4月15日"} {
		r, e = th.Discuss(t.Context(), s, r.Revision, q, nil)
		if e != nil || len(r.Proposals) != 0 || len(r.DraftChoices) != 4 {
			t.Fatal(q, e)
		}
	}
	r, e = th.Discuss(t.Context(), s, r.Revision, "３月１５日、2032-06-15", nil)
	if e != nil || len(r.Proposals) != 1 || len(r.Proposals[0].Result.Differences) != 4 || r.Proposals[0].Result.Differences[2].Start != "2032-06-15" {
		t.Fatal(r.Text, e)
	}
	th = new(Thread)
	r, e = th.Discuss(t.Context(), s, 0, "もう一度", next)
	if e != nil {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 1, r.DraftChoices[2], nil)
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].Start != "2032-05-15" {
		t.Fatal(r.Text, e)
	}
	th = new(Thread)
	if _, e = th.Discuss(t.Context(), s, 0, "選択", next); e != nil {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "別の相談です", func(context.Context, Turn) (string, error) { return `{"Answer":"どうぞ。"}`, nil })
	if e != nil || th.periods != nil || len(r.Proposals) > 0 {
		t.Fatal(e)
	}
}

func TestPeriodChoiceRequiresScopedLookup(t *testing.T) {
	s := gapSnapshot()
	for _, step := range []string{
		`{"ChooseBudgetPeriods":{"Version":"v","Rows":[{"Category":"食費","Mode":"daily","Yen":7}]}}`,
		`{"ChooseBudgetPeriods":{"Version":"v","Rows":[{"Category":"食費","Mode":"dated","Payment":"2032-05-16","Yen":7}]}}`,
	} {
		if _, e := s.Discuss(t.Context(), "候補", func(context.Context, Turn) (string, error) { return step, nil }); e == nil {
			t.Fatal(step)
		}
	}
}
