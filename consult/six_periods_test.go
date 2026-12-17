package consult

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// 架空の6期間。残額の期待値は利用額と請求内訳から直接計算する。
func TestSixPeriodsAfterInvoice(t *testing.T) {
	const start = "2032-01-15"
	const end = "2032-07-14"
	s := Snapshot{Version: "fixture", Opening: 5000, Anchor: 15, Start: start, End: end,
		Facts: []Fact{{ID: "cash", Category: "ATM", Date: "2032-01-16", Yen: yen(-5), Confidence: "confirmed"}}}
	day, _ := time.Parse(time.DateOnly, start)
	for i := range 6 {
		from := day.AddDate(0, i, 0)
		s.Budgets = append(s.Budgets, Budget{ID: fmt.Sprintf("home%d", i), Category: "生活費", Start: from.Format(time.DateOnly), End: from.AddDate(0, 1, -1).Format(time.DateOnly), Mode: "hold", Limit: 50})
	}
	s.Budgets = append(s.Budgets,
		Budget{ID: "food", Category: "食費", Start: start, End: "2032-02-14", Mode: "daily", Limit: 31},
		Budget{ID: "out", Category: "交際費", Start: start, End: "2032-02-14", Mode: "dated", Payment: "2032-01-22", Limit: 9},
		Budget{ID: "next", Category: "日用品", Start: start, End: "2032-02-14", Mode: "dated", Payment: "2032-02-10", Limit: 11})
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []PurchaseChange{
		{Purchase: Purchase{"market", "home0", "2032-01-17", "atm", "cash", "消耗品", 5}},
		{Purchase: Purchase{"store", "home0", "2032-01-18", "card", "purchase/store", "小物", 12}, PaymentDate: "2032-02-10"},
	} {
		r, e := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Purchase: &p})
		if e != nil || r.ID == "" {
			t.Fatal("purchase", e)
		}
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, p.Purchase.ID}); e != nil {
			t.Fatal(e)
		}
	}
	bill := Bill{Card: "A", Payment: "2032-02-10", Amount: 12}
	rule := Series{ID: "monthly", Category: "継続費", First: "2032-01-20", Last: "2032-06-20", Every: 1, Card: "A", MonthsLater: 1, PaymentDay: 10, Yen: -7}
	change := func(in ScheduleInput, op string) {
		before := b.Snapshot()
		in.Version = before.Version
		r, e := b.ReviewSchedule(in)
		if e != nil || r.ID == "" || !reflect.DeepEqual(b.Snapshot(), before) {
			t.Fatal(op, e)
		}
		for range 2 {
			if _, e = b.Import(ConfirmImport{r.ID, r.Version, op}); e != nil {
				t.Fatal(op, e)
			}
		}
	}
	change(ScheduleInput{Bills: []Bill{bill}, Rules: []Series{rule}, Assignments: []Assignment{{"store", "bill/A/2032-02"}}}, "pending")
	check := func(pending bool, required int64) {
		t.Helper()
		snapshot := b.Snapshot()
		o, e := snapshot.Cashflow()
		if e != nil || len(o.Required.Periods) != 6 || len(o.Planned.Periods) != 6 || o.Anchor != 15 || snapshot.Budgets[0].Spent != 17 {
			t.Fatal("periods", e)
		}
		uncertain := false
		for _, entry := range o.Entries {
			if entry.Category == "継続費" && entry.Date == bill.Payment && entry.PendingKind == "awaiting" && entry.Reason != "" {
				uncertain = true
			}
		}
		if uncertain != pending {
			t.Fatal("pending", uncertain)
		}
		// 必須分は現金の引き出し、最初の請求と翌月以降の固定費5回。
		// 利用済みの17を引いた生活費に、日割り・指定日・翌月払いの残枠を加える。
		for i, period := range o.Required.Periods {
			from := day.AddDate(0, i, 0)
			if period.Start != from.Format(time.DateOnly) || period.End != from.AddDate(0, 1, -1).Format(time.DateOnly) {
				t.Fatal(period)
			}
		}
		last, _ := time.Parse(time.DateOnly, end)
		days := int(last.Sub(day)/(24*time.Hour)) + 1
		if len(o.Required.Days) != days || len(o.Planned.Days) != days {
			t.Fatal("missing days")
		}
		balance, reserved := int64(5000), int64(0)
		for i, d := range o.Required.Days {
			at := day.AddDate(0, 0, i)
			planned := o.Planned.Days[i]
			if d.Date != at.Format(time.DateOnly) || d.Date != planned.Date {
				t.Fatal("dates", i)
			}
			if at.Day() == 15 {
				reserved += 50
			}
			if i == 0 {
				reserved -= 17
			}
			if i < 31 {
				reserved++
			}
			switch d.Date {
			case "2032-01-16":
				balance -= 5
			case "2032-01-22":
				reserved += 9
			case "2032-02-10":
				balance -= bill.Amount
				reserved += 11
			default:
				if at.Day() == 10 {
					balance -= 7
				}
			}
			if d.Closing != balance || planned.Closing != balance-reserved {
				t.Fatalf("%s: got %d/%d, want %d/%d", d.Date, d.Closing, planned.Closing, balance, balance-reserved)
			}
		}
		if balance != required || reserved != 6*50-17+31+9+11 {
			t.Fatal(balance, reserved)
		}
	}
	check(true, 5000-5-12-5*7)
	bill.Amount = 19
	bill.Confirmed = true
	bill.Included = map[string]int64{"monthly/2032-01": 7}
	change(ScheduleInput{Bills: []Bill{bill}}, "confirmed")
	check(false, 5000-5-19-5*7)
}
