package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestExpenseOverlap(t *testing.T) {
	s := expenseSample()
	before := clone(s)
	var th Thread
	for i, tc := range []struct {
		q, text string
		held    bool
		plans   int
	}{
		{"4月14日まで、4月10日に旅行費15000円なら？", "同日同額", true, 0},
		{keepExpense, "27000円", false, 1},
		{separateExpense, "確認待ちの支出がありません", false, 0},
		{"4月14日まで、4月10日に旅行費15000円なら？", "同日同額", true, 0},
		{separateExpense, "27000円から12000円", false, 2},
		{"15000円なら？", "同日同額", true, 0},
		{"4月9日", "27000円から12000円", false, 2},
		{"4月10日", "同日同額", true, 0},
		{"別件です。" + separateExpense, "確認待ちの支出がありません", false, 0},
	} {
		r, err := th.Discuss(t.Context(), s, uint64(i), tc.q, nil)
		if err != nil || r.ExpenseHeld != tc.held || len(r.ExpensePlans) != tc.plans || !strings.Contains(r.Text, tc.text) {
			t.Fatal(i, err, r.Text)
		}
		if tc.held && (!reflect.DeepEqual(r.DraftChoices, []string{keepExpense, separateExpense}) || len(r.Sources) != 1) {
			t.Fatal(i, r)
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("snapshot changed")
	}
}

func TestExpenseOverlapModel(t *testing.T) {
	s := expenseSample()
	s.Facts = append(s.Facts, Fact{ID: "hidden", Category: "private", Date: "2032-04-05", Yen: yen(-30000), Confidence: "unknown"})
	var th Thread
	r, err := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, firstExpense, lessExpense))
	if err != nil || !r.ExpenseHeld || len(r.ExpensePlans) != 0 || !strings.Contains(r.Text, "比較は完了していません") || strings.Contains(r.Text, "private") {
		t.Fatal(err, r)
	}
	r, err = th.Discuss(t.Context(), s, 1, keepExpense, nil)
	if err != nil || !strings.Contains(r.Text, "27000円") || !strings.Contains(r.Text, "未確認の入出金2件") || len(r.ExpensePlans) != 1 || r.ExpensePlans[0].Draft != nil {
		t.Fatal(err, r.Text)
	}
	if strings.Contains(strings.Join(th.previous, ""), "30000") {
		t.Fatal("trial leaked")
	}
}

func TestExpenseOverlapRecheckChoice(t *testing.T) {
	for _, choice := range []string{keepExpense, separateExpense} {
		b, _, c := updatedExpense(t, Fact{ID: "other", Category: "private", Date: "2032-04-05", Yen: yen(-30000), Confidence: "estimated"})
		saved := b.Snapshot()
		re, err := b.recheckExpense(c)
		if err != nil || !re.Reply.ExpenseHeld {
			t.Fatal(err)
		}
		th, err := b.thread(re.ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		r, err := th.Discuss(t.Context(), saved, re.Reply.Revision, choice, nil)
		if err != nil || !strings.Contains(r.Text, "2032-04-14") || !strings.Contains(r.Text, "-3000円") || !reflect.DeepEqual(saved, b.Snapshot()) {
			t.Fatal(err, r.Text)
		}
		if choice == separateExpense {
			if len(r.ExpensePlans) != 2 || !strings.Contains(r.Text, "-33000円") || r.ExpensePlans[1].Draft == nil || r.ExpensePlans[1].Draft.Row.Candidate.Distinct {
				t.Fatal(r.Text)
			}
		} else if len(r.ExpensePlans) != 1 || r.ExpensePlans[0].Plan.Total != 5000 {
			t.Fatal(r.Text)
		}
	}
}
