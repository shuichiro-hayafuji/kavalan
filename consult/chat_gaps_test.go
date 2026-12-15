package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func gapSnapshot() Snapshot {
	return Snapshot{Version: "v", Start: "2032-04-15", End: "2032-06-14", Anchor: 15, Opening: 600,
		Budgets: []Budget{
			{ID: "home", Category: "日用品", Start: "2032-04-15", End: "2032-05-14", Mode: "daily", Limit: 20},
			{ID: "food", Category: "食費", Start: "2032-04-15", End: "2032-05-14", Mode: "daily", Limit: 100},
			{ID: "zero", Category: "他の費目", Start: "2032-04-15", End: "2032-06-01", Mode: "daily", Limit: 0},
		}}
}
func TestScopedBudgetGaps(t *testing.T) {
	s := gapSnapshot()
	s.ForecastStart = "2032-04-23"
	q := Query{Kind: "budget_slots", Category: "他の費目", Start: "2032-05-15", End: "2032-06-08"}
	r, e := s.Select(q)
	if e != nil || len(r.Slots) != 0 || !reflect.DeepEqual(r.BudgetGaps, []BudgetGap{{q.Category, "2032-06-02", q.End}}) {
		t.Fatal(r, e)
	}
	q.Category = "初めての費目"
	r, e = s.Select(q)
	if e != nil || len(r.Slots) != 0 || !reflect.DeepEqual(r.BudgetGaps, []BudgetGap{{q.Category, q.Start, q.End}}) {
		t.Fatal(r, e)
	}
	q.Start = s.Start
	if _, e = s.Select(q); e == nil {
		t.Fatal("基準日より前も照会できました")
	}
}

func TestChatBudgetCheckPrivacy(t *testing.T) {
	s := gapSnapshot()
	for _, op := range []string{
		`{"Room":{"Version":"v","BudgetID":"home"}}`,
		`{"Funding":{"Version":"v","ExcludeEstimatedIncome":true}}`,
		`{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"食費","Start":"2032-05-15","Mode":"rate","Yen":6}]}}`,
	} {
		created := strings.Contains(op, "NewBudgetPreview")
		r, e := s.Discuss(t.Context(), "条件を比較", func(_ context.Context, turn Turn) (string, error) {
			if len(turn.History) == 0 {
				return op, nil
			}
			h := turn.History[0]
			b, _ := json.Marshal(turn)
			if strings.Contains(string(b), "他の費目") || h.BudgetGapCounts == nil || h.BudgetGapCounts.Current != 3 || created && (h.BudgetGapCounts.Proposed == nil || *h.BudgetGapCounts.Proposed != 2) {
				t.Fatal("照会範囲か未設定区間数が不正です", h.BudgetGapCounts)
			}
			return `{"Answer":"暫定です。"}`, nil
		})
		if e != nil || len(r.BudgetChecks) == 0 || !reflect.DeepEqual(r.BudgetChecks[0].Gaps, s.budgetGaps()) {
			t.Fatal(e, r.BudgetChecks)
		}
		if created && (len(r.BudgetChecks) != 2 || len(r.BudgetChecks[1].Gaps) != 2) {
			t.Fatal(r.BudgetChecks)
		}
	}
}

func TestChatBudgetChecksAcrossRevisions(t *testing.T) {
	s := gapSnapshot()
	th := new(Thread)
	r, e := th.Discuss(t.Context(), s, 0, "日用品の案", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"日用品","Start":"2032-05-15","Mode":"dated","Payment":"2032-05-15","Yen":11}]}}`, nil
		}
		return `{"Answer":"未反映です。"}`, nil
	})
	if e != nil || len(r.BudgetChecks) != 2 {
		t.Fatal(e, r.BudgetChecks)
	}
	expected := r.BudgetChecks[1].Gaps
	for _, gap := range expected {
		if gap.Category == "日用品" {
			t.Fatal(gap)
		}
	}
	r, e = th.Discuss(t.Context(), s, 1, "この案で日用品の上限は？", nil)
	if e != nil || len(r.BudgetChecks) != 1 || !reflect.DeepEqual(r.BudgetChecks[0].Gaps, expected) {
		t.Fatal(e, r.BudgetChecks)
	}
	r, e = th.Discuss(t.Context(), s, 2, "この上限で試算して", nil)
	if e != nil || len(r.Funding) != 1 || len(r.BudgetChecks) != 2 || !reflect.DeepEqual(r.BudgetChecks[1].Gaps, expected) || !reflect.DeepEqual(s, gapSnapshot()) {
		t.Fatal(e, r.BudgetChecks)
	}
}

func TestChatBudgetCheckComplete(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-04-15", End: "2032-05-14", Anchor: 15}
	th := new(Thread)
	r, e := th.Discuss(t.Context(), s, 0, "まとめて", budgetGroup)
	if e != nil || len(r.BudgetChecks) != 2 || len(r.BudgetChecks[0].Gaps) != 1 || len(r.BudgetChecks[1].Gaps) != 0 {
		t.Fatal(e, r.BudgetChecks)
	}
	r, e = th.Discuss(t.Context(), s, 1, "この案で交際費の上限は？", nil)
	if e != nil || len(r.Rooms) != 1 || len(r.BudgetChecks) != 0 {
		t.Fatal(e, r.BudgetChecks)
	}
}
