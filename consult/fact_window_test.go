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
		{ID: "past", Category: "反映済み", Date: s.Start, Yen: yen(-9), Confidence: "confirmed"},
		{ID: "pending", Category: "確認待ち", Date: s.Start, Yen: yen(16), Confidence: "unknown"},
		{ID: "zero", Category: "ゼロ", Date: s.Start, Yen: yen(0), Confidence: "confirmed"},
		{ID: "later", Category: "期間外", Date: "2032-07-15", Yen: yen(-30), Confidence: "estimated"},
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
	s.Facts = append(s.Facts, Fact{ID: "in", Category: "給与", Date: s.End, Yen: yen(7), Confidence: "estimated"})
	after, e := s.Discuss(t.Context(), "日用品の上限", next)
	if e != nil || len(after.FactWindows) != 1 || !strings.HasPrefix(after.FactWindows[0].Warning, "試算前の出金") || after.FactWindows[0].EstimatedIncome != 1 || before.FactWindows[0].EstimatedIncome != 0 {
		t.Fatal(e, after.FactWindows)
	}
	s.Facts = append(s.Facts, Fact{ID: "out", Category: "出金", Date: s.Start, Yen: yen(-7), Confidence: "confirmed"})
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
			{ID: "old", Category: "対象外", Date: "2031-12-26", Yen: yen(9), Confidence: "confirmed"},
			{ID: "a", Category: "初日", Date: "2031-12-27", Yen: yen(-1), Confidence: "estimated"},
			{ID: "b", Category: "期末", Date: "2032-01-14", Yen: yen(-1), Confidence: "confirmed"},
			{ID: "c", Category: "翌期", Date: "2032-01-15", Yen: yen(1), Confidence: "confirmed"},
			{ID: "d", Category: "期限", Date: "2032-03-15", Yen: yen(1), Confidence: "estimated"},
			{ID: "e", Category: "期限後", Date: "2032-03-16", Yen: yen(-1), Confidence: "estimated"},
			{ID: "pending", Category: "確認待ち", Date: "2032-02-29", Yen: yen(-3), Confidence: "unknown"},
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
