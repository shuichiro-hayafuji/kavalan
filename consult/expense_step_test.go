package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const firstExpense = `{"ExpenseTrial":{"Version":"v","Payment":"2032-04-05","Through":"2032-04-14","Yen":50000}}`
const lessExpense = `{"ExpenseTrial":{"Version":"v","Yen":30000}}`

func TestExpenseStep(t *testing.T) {
	s := expenseSample()
	before := clone(s)
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "出費を比較したい", func(_ context.Context, turn Turn) (string, error) {
		if turn.ExpenseAvailable {
			t.Fatal("no prior")
		}
		n := len(turn.History)
		if n == 0 {
			return firstExpense, nil
		}
		var v expenseSummary
		x := turn.History[n-1]
		if x.BudgetGapCounts == nil || json.Unmarshal([]byte(x.Result), &v) != nil || v.CurrentClosing != 27000 || v.ProposedClosing != []int64{0, -23000, -3000}[n] || v.ProposedRequired != []int64{0, 25000, 5000}[n] || v.UnknownFacts != 1 || v.FirstIncrease == nil {
			t.Fatal(x)
		}
		if n == 1 {
			return lessExpense, nil
		}
		return `{"Answer":"どちらも仮定です。"}`, nil
	})
	if e != nil || len(r.Sources) != 2 || len(r.Proposals) > 0 || !strings.Contains(r.Text, "-23000円") || !strings.Contains(r.Text, "-3000円") || r.LocalPreview {
		t.Fatal(r, e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "もう少し抑えた場合はどうですか", func(_ context.Context, turn Turn) (string, error) {
		if !turn.ExpenseAvailable || len(turn.Previous) != 1 || strings.Contains(turn.Previous[0], "出費を比較") || strings.Contains(turn.Previous[0], "30000") {
			t.Fatal(turn)
		}
		if len(turn.History) == 0 {
			return `{"ExpenseTrial":{"Version":"v","Yen":10000}}`, nil
		}
		return `{"Answer":"再計算しました。"}`, nil
	})
	if e != nil || !strings.Contains(r.Text, "27000円から17000円") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 2, "２万円なら？", nil)
	if e != nil || !r.LocalPreview || !strings.Contains(r.Text, "27000円から7000円") || !strings.Contains(r.Text, "2032-04-05") || !reflect.DeepEqual(before, s) {
		t.Fatal(e, r.Text)
	}
	_, e = th.Discuss(t.Context(), s, 3, "別の相談", cardSteps(t, `{"Answer":"別の回答"}`))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = th.Discuss(t.Context(), s, 4, "ほかの条件", cardSteps(t, lessExpense)); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
}

func TestExpenseStepGuards(t *testing.T) {
	s := expenseSample()
	const query = `{"Query":{"Kind":"period_ends","Start":"2032-03-15","End":"2032-04-14"}}`
	next := strings.Replace(firstExpense, "50000", "40000", 1)
	r, e := s.Discuss(t.Context(), "比較", cardSteps(t, query, firstExpense, next, `{"Answer":"比較しました。"}`))
	if e != nil || len(r.Sources) != 3 {
		t.Fatal(e, r)
	}
	for _, steps := range [][]string{
		{lessExpense},
		{strings.Replace(firstExpense, "50000", "-1", 1)},
		{strings.Replace(firstExpense, "50000", "1000000000", 1)},
		{strings.Replace(firstExpense, "50000", "1.5", 1)},
		{strings.Replace(firstExpense, "04-05", "04-31", 1)},
		{strings.Replace(firstExpense, "04-14", "04-04", 1)},
		{strings.Replace(firstExpense, "04-14", "05-01", 1)},
		{strings.Replace(firstExpense, "04-05", "03-14", 1)},
		{strings.Replace(firstExpense, "50000", `50000,"Save":true`, 1)},
		{strings.Replace(firstExpense, "}}", `},"Answer":"保存"}`, 1)},
		{query, strings.Replace(firstExpense, "04-14", "04-13", 1)},
		{firstExpense, query}, {firstExpense, firstExpense}, {firstExpense, strings.Replace(next, "04-05", "04-06", 1)},
		{firstExpense, strings.Replace(next, "04-14", "04-15", 1)},
		{`{"Query":{"Kind":"budgets","Start":"2032-03-15","End":"2032-04-14"}}`, firstExpense},
	} {
		if _, e := s.Discuss(t.Context(), "比較", cardSteps(t, steps...)); !errors.Is(e, ErrStep) {
			t.Fatal(steps, e)
		}
	}
	if _, e := s.Discuss(t.Context(), "比較", cardSteps(t, strings.Replace(firstExpense, `"v"`, `"old"`, 1))); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestExpenseStepLimit(t *testing.T) {
	s := expenseSample()
	steps := []string{firstExpense}
	for _, amount := range []string{"41000", "42000", "43000", "44000", "45000"} {
		steps = append(steps, strings.Replace(lessExpense, "30000", amount, 1))
	}
	r, e := s.Discuss(t.Context(), "比較", cardSteps(t, append(steps, `{"Answer":"比較しました。"}`)...))
	if e != nil || len(r.Sources) != 6 {
		t.Fatal(e, r.Sources)
	}
	if _, e = s.Discuss(t.Context(), "比較", cardSteps(t, append(steps, lessExpense)...)); !errors.Is(e, ErrLimit) {
		t.Fatal(e)
	}
}
