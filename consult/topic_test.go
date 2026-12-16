package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestExplicitTopicBudget(t *testing.T) {
	b, _, old := appFixture(t)
	s := b.Snapshot()
	th, _ := b.thread(old.ThreadID)
	ask := func(ctx context.Context, turn Turn) (string, error) {
		if len(turn.Previous) != 0 || turn.ExpenseAvailable || turn.StopAvailable || turn.Question != "通常の残高は？" {
			t.Fatalf("old context: %d, %q", len(turn.Previous), turn.Question)
		}
		return `{"Answer":"新しい回答"}`, nil
	}
	r, e := th.Discuss(t.Context(), s, old.Revision, "別の相談です。通常の残高は？", ask)
	if e != nil || r.Revision != old.Revision+1 || r.PreviousCount != 0 || len(th.coverages) > 0 || len(th.previous) != 1 {
		t.Fatal(e, r.Revision)
	}
	if _, e = b.Adopt(old); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	old.Revision = r.Revision
	if _, e = b.Adopt(old); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("budget changed")
	}
	_, e = th.Discuss(t.Context(), s, r.Revision, "もう少し詳しく", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.Previous) != 1 || !strings.Contains(turn.Previous[0], "新しい回答") || strings.Contains(turn.Previous[0], "2案") {
			t.Fatal("unexpected history")
		}
		return `{"Answer":"詳細"}`, nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestExplicitTopicTrial(t *testing.T) {
	s := expenseSample()
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "4月14日まで、4月5日に旅行費5万円なら？", nil)
	if e != nil || len(r.ExpensePlans) != 2 {
		t.Fatal(e)
	}
	_, e = th.Discuss(t.Context(), s, 1, "別件です、見通しは？", func(_ context.Context, turn Turn) (string, error) {
		if turn.ExpenseAvailable || len(turn.Previous) != 0 {
			t.Fatal("trial sent")
		}
		return "", ErrQuota
	})
	if !errors.Is(e, ErrQuota) || th.revision != 1 {
		t.Fatal(e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "3万円なら？", nil)
	if e != nil || !strings.Contains(r.Text, "2032-04-14") || !strings.Contains(r.Text, "2032-04-05") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 2, "新しい相談：旅行費2万円なら？", nil)
	if e != nil || len(r.ExpensePlans) != 0 || !strings.Contains(r.Text, "支払日") || !strings.Contains(r.Text, s.End) || th.expense.day != "" {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 3, "4月20日", nil)
	if e != nil || len(r.ExpensePlans) != 2 || r.ExpensePlans[1].Amount != 20000 {
		t.Fatal(e, r.Text)
	}
}

func TestTopicMarker(t *testing.T) {
	for _, q := range []string{"別件の支払い", "新しい相談を始める方法は？", "別の相談ですか？", "「別の相談」と言えばいい？", "旅行費の別件です。残高は？", "3万円なら？"} {
		if got, ok := splitTopic(q); ok || got != q {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"別件です。残高は？", "別の相談：残高は？", "  新しい相談\r\n残高は？", "話題を変えます、残高は？"} {
		if got, ok := splitTopic(q); !ok || got != "残高は？" {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"別の相談", "別の相談です。", "別の話題", "新しい相談", "別の相談をしたい"} {
		if _, ok := splitTopic(q); !ok {
			t.Fatal(q)
		}
	}
}

func TestTopicRace(t *testing.T) {
	s := expenseSample()
	var th Thread
	if _, err := th.Discuss(t.Context(), s, 0, "4月14日まで、4月5日に旅行費5万円なら？", nil); err != nil {
		t.Fatal(err)
	}
	_, err := th.Discuss(t.Context(), s, 1, "別件です。残高は？", func(ctx context.Context, turn Turn) (string, error) {
		if _, e := th.Discuss(ctx, s, 1, "3万円なら？", nil); e != nil {
			t.Fatal(e)
		}
		return `{"Answer":"遅延した回答"}`, nil
	})
	if !errors.Is(err, ErrStale) || th.revision != 2 || th.expense.amount != 30000 || len(th.previous) != 2 {
		t.Fatal(err)
	}
}
