package consult

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestChatFactWindow(t *testing.T) {
	s := gapSnapshot()
	s.AsOf = s.Start + "T09:00:00+09:00"
	s.BalanceSource = "demo"
	s.Evidence = map[string]Evidence{"past": {Included: true}}
	s.Facts = []Fact{
		{"past", "反映済み", s.Start, yen(-9), "confirmed"},
		{"pending", "確認待ち", s.Start, yen(16), "unknown"},
		{"zero", "ゼロ", s.Start, yen(0), "confirmed"},
		{"later", "期間外", "2032-07-15", yen(-30), "estimated"},
	}
	next := func(_ context.Context, turn Turn) (string, error) {
		raw, _ := json.Marshal(turn)
		if strings.Contains(string(raw), "FactWindows") {
			t.Fatal("画面用の件数がモデルに渡った")
		}
		if len(turn.History) == 0 {
			return `{"Room":{"Version":"v","BudgetID":"home"}}`, nil
		}
		return `{"Answer":"試算しました。"}`, nil
	}
	before, e := s.Discuss(t.Context(), "日用品の上限", next)
	if e != nil || len(before.FactWindows) != 1 || !strings.Contains(before.FactWindows[0].Warning, "試算前の入出金") {
		t.Fatal(e, before.FactWindows)
	}
	s.Facts = append(s.Facts, Fact{"in", "給与", s.End, yen(7), "estimated"})
	after, e := s.Discuss(t.Context(), "日用品の上限", next)
	if e != nil || len(after.FactWindows) != 1 || !strings.HasPrefix(after.FactWindows[0].Warning, "試算前の出金") || after.FactWindows[0].EstimatedIncome != 1 || before.FactWindows[0].EstimatedIncome != 0 {
		t.Fatal(e, after.FactWindows)
	}
	s.Facts = append(s.Facts, Fact{"out", "出金", s.Start, yen(-7), "confirmed"})
	windows := s.factWindows(&Reply{Funding: []FundingResult{{Through: s.Start}, {Through: s.Start}, {}}})
	if len(windows) != 2 || !strings.HasPrefix(windows[0].Warning, "試算前の入金") || windows[1].Warning != "" || windows[1].ConfirmedExpense != 1 {
		t.Fatal(windows)
	}
}

func TestChatFactWindowLinked(t *testing.T) {
	s := mealBillFixture(t)
	win := s.factWindows(&Reply{})[0]
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, entry := range o.Entries {
		if !entry.Budget && entry.Reason == "" && entry.Yen != nil && *entry.Yen < 0 {
			n++
		}
	}
	if win.ConfirmedExpense != 1 || n != win.ConfirmedExpense+win.EstimatedExpense {
		t.Fatal(n, win)
	}
}
