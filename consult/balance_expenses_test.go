package consult

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestBalanceExpensesCutoff(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-14", End: "2032-03-17", Anchor: 15,
		Budgets: []Budget{{ID: "food", Category: "食費", Start: "2032-03-14", End: "2032-03-17", Limit: 40, Mode: "daily"}},
		Facts: []Fact{
			{ID: "first", Category: "1", Date: "2032-03-14", Yen: yen(-2), Confidence: "unknown"},
			{ID: "due", Category: "2", Date: "2032-03-15", Yen: yen(-6), Confidence: "unknown"},
			{ID: "late", Category: "3", Date: "2032-03-16", Yen: yen(math.MinInt64), Confidence: "unknown"},
			{ID: "unknown", Category: "4", Date: "", Yen: yen(-50), Confidence: "unknown"},
			{ID: "missing", Category: "5", Date: "2032-03-15", Yen: nil, Confidence: "unknown"},
			{ID: "extra", Category: "6", Date: "2032-03-15", Yen: yen(70), Confidence: "unknown"},
			{ID: "income", Category: "7", Date: "2032-03-15", Yen: yen(5), Confidence: "estimated"},
		}}
	before := clone(s)
	const end = "2032-03-15"
	r, e := s.balanceExpenses(end)
	if e != nil || r.PendingAmount != 8 || r.PendingCount != 2 || r.Through != end || r.Current.Total != 15 || r.Proposed.Total != 23 || r.UnknownFacts != 5 || r.Unknown.Undated != 1 || r.Unknown.MissingAmount != 1 || r.ExcludeEstimatedIncome || len(r.Proposed.Periods) != 2 || r.Proposed.Periods[1].Additional != 11 || r.FirstIncrease == nil || r.FirstIncrease.Date != s.Start || r.FirstIncrease.Extra != 2 {
		t.Fatal(e, r)
	}
	req := EvidenceRequest{Version: s.Version, Through: end, Query: Query{Kind: "room_unknown"}, IncludeAwaitingExpenses: true}
	rows, e := s.evidenceRows(req)
	if e != nil || len(rows) != 5 {
		t.Fatal(e, rows)
	}
	for _, row := range rows {
		if row.Date > end || row.TrialDebit != (row.Category == "1" || row.Category == "2") {
			t.Fatal(row)
		}
	}
	req.IncludeAwaitingExpenses = false
	rows, e = s.evidenceRows(req)
	if e != nil || len(rows) != 5 || rows[0].TrialDebit {
		t.Fatal(e, rows)
	}
	for _, invalid := range []string{"2032-03-13", "2032-03-18", "2032-03-99"} {
		req.Through = invalid
		if _, err := s.evidenceRows(req); !errors.Is(err, ErrCandidate) {
			t.Fatal(invalid, err)
		}
		if _, err := s.balanceExpenses(invalid); !errors.Is(err, ErrChange) {
			t.Fatal(invalid, err)
		}
	}
	if _, err := s.balanceExpenses(s.End); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("家計が変化")
	}
}

func TestBalanceExpensesConversation(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "expense", Category: "private", Date: "2032-02-15", Yen: yen(-9), Confidence: "unknown"})
	c := balanceContext{Ends: []string{"2032-02-14", "2032-02-15"}}
	prompt, ok := c.follow(s, expenseNeed)
	if !ok || len(prompt.DraftChoices) != 2 || len(prompt.Funding) != 0 {
		t.Fatal(prompt)
	}
	if prompt.DraftChoices[0] != "2032-02-14まで" {
		t.Fatal(prompt.DraftChoices)
	}
	early, ok := prompt.balance.follow(s, prompt.DraftChoices[0])
	if !ok || len(early.Funding) != 1 || early.Funding[0].PendingCount != 0 || early.Funding[0].Current.Total != early.Funding[0].Proposed.Total {
		t.Fatal(early)
	}
	detail, ok := c.follow(s, balanceChoice("2032-02-15"))
	if !ok || detail.DraftChoices[0] != expenseNeed+"？" {
		t.Fatal(detail)
	}
	thread := Thread{balance: detail.balance}
	answer, err := thread.Discuss(t.Context(), s, 0, detail.DraftChoices[0], nil)
	if err != nil || len(answer.Funding) != 1 || answer.Funding[0].PendingCount != 1 || answer.Funding[0].Through != "2032-02-15" || len(answer.Proposals) > 0 || strings.Contains(answer.Text, "private") || len(answer.FactWindows) != 1 || answer.FactWindows[0].End != "2032-02-15" {
		t.Fatal(err, answer)
	}
	if strings.Contains(thread.previous[0], "手取り") {
		t.Fatal("試算結果を履歴に保存")
	}
}
