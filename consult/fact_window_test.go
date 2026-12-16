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

func TestChatFactPeriods(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", ForecastStart: "2031-12-27", End: "2032-04-14", Anchor: 15,
		BalanceSource: "test", AsOf: "2031-12-27T13:00:00+09:00",
		Facts: []Fact{
			{"old", "対象外", "2031-12-26", yen(9), "confirmed"},
			{"a", "初日", "2031-12-27", yen(-1), "estimated"},
			{"b", "期末", "2032-01-14", yen(-1), "confirmed"},
			{"c", "翌期", "2032-01-15", yen(1), "confirmed"},
			{"d", "期限", "2032-03-15", yen(1), "estimated"},
			{"e", "期限後", "2032-03-16", yen(-1), "estimated"},
			{"pending", "確認待ち", "2032-02-29", yen(-3), "unknown"},
		}}
	windows := s.factWindows(&Reply{Funding: []FundingResult{{Through: "2032-03-15"}, {}}})
	if len(windows) != 2 || len(windows[0].Periods) != 4 {
		t.Fatal(windows)
	}
	w := windows[0]
	expected := []FactPeriod{
		{Start: s.ForecastStart, End: "2032-01-14", ConfirmedExpense: 1, EstimatedExpense: 1, Missing: "入金0件"},
		{Start: "2032-01-15", End: "2032-02-14", ConfirmedIncome: 1, Missing: "出金0件"},
		{Start: "2032-02-15", End: "2032-03-14", Missing: "入出金ともに0件"},
		{Start: "2032-03-15", End: "2032-03-15", EstimatedIncome: 1, Missing: "出金0件"},
	}
	for i, p := range w.Periods {
		if p != expected[i] {
			t.Fatal(i, p)
		}
	}
	if w.Warning != "" || w.ConfirmedIncome != 1 || w.EstimatedIncome != 1 || w.ConfirmedExpense != 1 || w.EstimatedExpense != 1 {
		t.Fatal(w)
	}
	if windows[1].Periods[3].Missing != "" || windows[1].EstimatedExpense != 2 || windows[1].Periods[3].End != s.End {
		t.Fatal(windows[1])
	}
	s.Anchor = 1
	periods := s.factWindows(&Reply{})[0].Periods
	if periods[0].End != "2031-12-31" || periods[2].End != "2032-02-29" {
		t.Fatal(periods)
	}
}
