package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func budgetGroup(_ context.Context, t Turn) (string, error) {
	if len(t.History) > 0 {
		return `{"Answer":"未反映の試算です。"}`, nil
	}
	return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"食費","Start":"2032-04-15","Mode":"rate","Yen":10},{"Category":"日用品","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-15","Yen":50},{"Category":"交際費","Start":"2032-04-15","Mode":"dated","Payment":"2032-04-19","Yen":90}]}}`, nil
}

func TestNewGroupKeepsFood(t *testing.T) {
	initial := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15, Opening: 340, Facts: []Fact{{ID: "pay", Category: "手当", Date: "2032-04-17", Yen: yen(80), Confidence: "estimated"}}}
	book, err := NewBook(initial)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	revision := uint64(0)
	ask := func(q string, next Next) Reply {
		t.Helper()
		reply, e := th.Discuss(t.Context(), book.Snapshot(), revision, q, next)
		if e != nil {
			t.Fatal(q, e)
		}
		revision = reply.Revision
		return reply
	}
	first := ask("3費目", budgetGroup)
	if len(first.Proposals) != 1 || first.Proposals[0].Result.Impact.Proposed.Total != 20 {
		t.Fatal(first.Text)
	}
	held := ask("食費を維持して、60円なら？", nil)
	if len(held.Proposals) != 0 || !strings.Contains(held.Text, "費目") {
		t.Fatal(held.Text)
	}
	if _, e := book.Adopt(Choice{id, "v", "hidden", revision, 1}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	second := ask("交際費です", nil)
	if len(second.Proposals) != 1 || !strings.Contains(second.Text, "20円 → 0円") || !strings.Contains(second.Text, "2032-05-13 → なし") {
		t.Fatal(second.Text)
	}
	blocked := ask("食費を1日5円に", nil)
	if len(blocked.Proposals) != 0 || !strings.Contains(blocked.Text, "維持") {
		t.Fatal(blocked.Text)
	}
	changed := ask("日用品を30円、交際費を45円に", nil)
	if len(changed.Proposals) != 1 || changed.Funding[0].Proposed.Total != 0 {
		t.Fatal(changed.Text)
	}
	funding := ask("この案で見込み入金を除くと副業はいくら必要？", nil)
	if len(funding.Funding) != 1 || funding.Funding[0].Proposed.Total != 35 {
		t.Fatal(funding.Text)
	}
	final := ask("日用品だけを２０円に", nil)
	if len(final.Funding) != 1 || !final.Funding[0].ExcludeEstimatedIncome || !strings.Contains(final.Text, "35円 → 25円") || !reflect.DeepEqual(book.Snapshot(), initial) {
		t.Fatal(final.Text)
	}
	result, err := book.Adopt(Choice{id, "v", "save", revision, 1})
	if err != nil {
		t.Fatal(err)
	}
	s := book.Snapshot()
	if !reflect.DeepEqual(final.Proposals[0].Result.Proposed, result.Current) || !reflect.DeepEqual(s.Facts, initial.Facts) || len(s.Budgets) != 3 || s.Budgets[0].Limit != 300 || s.Budgets[1].Limit != 20 || s.Budgets[2].Limit != 45 || s.Budgets[2].Payment != "2032-04-19" {
		t.Fatal(s.Budgets)
	}
}

func TestReviseNewBudgetAction(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15}
	th := new(Thread)
	_, e := th.Discuss(t.Context(), s, 0, "3費目", budgetGroup)
	if e != nil {
		t.Fatal(e)
	}
	action := func(raw string) Next {
		return func(_ context.Context, in Turn) (string, error) {
			if len(in.History) == 0 {
				return raw, nil
			}
			return `{"Answer":"比較しました。"}`, nil
		}
	}
	for _, invalid := range []string{
		`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"食費","Yen":5}]}}`,
		`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"日用品","Yen":5,"Payment":"2032-04-20"}]}}`,
		`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"交通費","Yen":5}]}}`,
		`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"交際費","Yen":5},{"Category":"交際費","Yen":6}]}}`,
		`{"ReviseNewBudget":{"Version":"old","Edits":[{"Category":"交際費","Yen":5}]}}`,
	} {
		if _, e = th.Discuss(t.Context(), s, 1, "食費を維持して交際費だけ調整", action(invalid)); e == nil {
			t.Fatal(invalid)
		}
	}
	r, e := th.Discuss(t.Context(), s, 1, "食費を維持して交際費を少し減らしたい", action(`{"ReviseNewBudget":{"Version":"v","Edits":[{"Category":"交際費","Yen":70}]}}`))
	if e != nil || len(r.Proposals) != 1 {
		t.Fatal(e)
	}
	d := r.Proposals[0].Result.Differences
	if len(d) != 3 || d[0].After != 300 || d[1].After != 50 || d[2].After != 70 || d[2].New.Payment != "2032-04-19" {
		t.Fatal(d)
	}
}

func TestNewGroupRepeatedMonth(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-06-14", Anchor: 15}
	th := new(Thread)
	_, e := th.Discuss(t.Context(), s, 0, "両月", func(_ context.Context, in Turn) (string, error) {
		if len(in.History) == 0 {
			return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"日用品","Start":"2032-04-15","Mode":"daily","Yen":50},{"Category":"日用品","Start":"2032-05-15","Mode":"daily","Yen":60}]}}`, nil
		}
		return `{"Answer":"2期間です。"}`, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "日用品を70円に", nil)
	if e != nil || len(r.Proposals) > 0 || !strings.Contains(r.Text, "開始日") {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, "2032-05-15からの日用品を70円に", nil)
	if e != nil || len(r.Proposals) != 1 {
		t.Fatal(r.Text, e)
	}
	d := r.Proposals[0].Result.Differences
	if d[0].After != 50 || d[1].After != 70 {
		t.Fatal(d)
	}
}

func TestNewGroupTopicSwitch(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15}
	th := new(Thread)
	if _, err := th.Discuss(t.Context(), s, 0, "3費目", budgetGroup); err != nil {
		t.Fatal(err)
	}
	if _, err := th.Discuss(t.Context(), s, 1, "60円なら？", nil); err != nil {
		t.Fatal(err)
	}
	r, e := th.Discuss(t.Context(), s, 2, "別の相談をしたい", func(context.Context, Turn) (string, error) { return `{"Answer":"どんな相談ですか？"}`, nil })
	if e != nil || r.Text != "どんな相談ですか？" || th.newWait != nil || len(r.Proposals) != 0 {
		t.Fatal(r.Text, e)
	}
}
