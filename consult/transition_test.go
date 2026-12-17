package consult

import (
	"reflect"
	"testing"
	"time"
)

// 架空の半年間を独立した期末残高と照合する。入金と定期券の購入が重なっても、
// カード払いの定期券が残高に影響するのは翌月の引落日だけ。
func TestSixPeriodsIncomeTransition(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-06-14", Anchor: 15, Opening: 50,
		Facts: []Fact{
			{ID: "contract", Category: "業務委託報酬", Date: "2032-03-15", Yen: yen(24), Confidence: "estimated"},
			{ID: "bonus", Category: "入社一時金", Date: "2032-03-15", Yen: yen(30), Confidence: "estimated"},
		}}
	first, _ := time.Parse(time.DateOnly, s.Start)
	for i, n := range []int64{31, 31, 29, 31, 30, 31} {
		start := first.AddDate(0, i, 0).Format(time.DateOnly)
		s.Budgets = append(s.Budgets, Budget{ID: start, Category: "食費", Start: start, End: first.AddDate(0, i+1, -1).Format(time.DateOnly), Limit: n, Mode: "daily"})
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	rules := []Series{
		{ID: "old", Category: "給与", First: "2032-01-15", Last: "2032-03-15", Every: 1, Yen: 60},
		{ID: "new", Category: "給与", First: "2032-04-15", Every: 1, Yen: 75},
		{ID: "loan", Category: "返済", First: "2031-12-27", Every: 1, Yen: -5, ByMonth: map[time.Month]int64{1: -35, 7: -35}},
		{ID: "short", Category: "定期券", First: "2031-12-15", Last: "2031-12-15", Every: 1, Yen: -18, Card: "A", MonthsLater: 1, PaymentDay: 10},
		{ID: "long", Category: "定期券", First: "2032-02-02", Every: 3, Yen: -28, Card: "A", MonthsLater: 1, PaymentDay: 10},
	}
	preview, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: rules})
	if e != nil || preview.ID == "" || b.Snapshot().Version != s.Version {
		t.Fatal(e, preview.ID)
	}
	saved, e := b.Import(ConfirmImport{preview.ID, s.Version, "transition"})
	if e != nil || !reflect.DeepEqual(saved.Current, preview.After) {
		t.Fatal(e)
	}
	state := b.Snapshot()
	c, e := state.Cashflow()
	if e != nil || len(c.Planned.Periods) != 6 || len(c.Required.Periods) != 6 {
		t.Fatal(e)
	}
	required := []int64{27, 52, 79, 188, 258, 300}
	planned := []int64{-4, -10, -12, 66, 106, 117}
	// 予定表を読み戻さず、各日の純増減から独立に再計算する。
	changes := map[string]int64{
		"2031-12-27": -5, "2032-01-10": -18, "2032-01-15": 60, "2032-01-27": -35,
		"2032-02-15": 60, "2032-02-27": -5, "2032-03-10": -28,
		"2032-03-15": 60 + 24 + 30, "2032-03-27": -5, "2032-04-15": 75, "2032-04-27": -5,
		"2032-05-15": 75, "2032-05-27": -5, "2032-06-10": -28,
	}
	if len(c.Required.Days) != 183 || len(c.Planned.Days) != 183 {
		t.Fatal("対象日数")
	}
	balance := s.Opening
	for i, d := range c.Required.Days {
		date := first.AddDate(0, 0, i).Format(time.DateOnly)
		balance += changes[date]
		if d.Date != date || d.Closing != balance || c.Planned.Days[i].Date != date || c.Planned.Days[i].Closing != balance-int64(i+1) {
			t.Fatal(date, d, c.Planned.Days[i])
		}
	}
	pos := 0
	for i, p := range c.Planned.Periods {
		pos += int(s.Budgets[i].Limit)
		a, z := c.Required.Days[pos-1], c.Planned.Days[pos-1]
		if p.Start != s.Budgets[i].Start || p.End != s.Budgets[i].End || a.Date != p.End || z.Date != p.End || a.Closing != required[i] || z.Closing != planned[i] {
			t.Fatalf("期間%d 必須支出後%d 予算込み%d", i+1, a.Closing, z.Closing)
		}
	}
	f, e := state.Funding(FundingRequest{Version: state.Version, AvailableFrom: "2032-01-15"})
	if e != nil || f.Current.Total != 12 || f.Current.BeforeAvailable != 4 {
		t.Fatal(e, f.Current.Total, f.Current.BeforeAvailable)
	}

	for i, want := range []int64{4, 6, 2, 0, 0, 0} {
		if c.Planned.Periods[i].Additional != want || f.Current.Periods[i].Additional != want {
			t.Fatal(i, c.Planned.Periods[i], f.Current.Periods[i])
		}
	}
}
