package consult

import (
	"reflect"
	"testing"
)

func TestRoomBoundary(t *testing.T) {
	for _, mode := range []string{"daily", "dated"} {
		for cash := int64(0); cash <= 30; cash++ {
			s := fundingFixture()
			s.Opening = cash
			b := &s.Budgets[0]
			b.End = "2032-02-19"
			b.Mode = mode
			b.Payment = "2032-03-01"
			if mode == "daily" {
				b.Payment = ""
			}
			before := clone(s)
			r, e := s.SpendingLimit(RoomRequest{"v", "home"})
			if e != nil || !r.Feasible || !reflect.DeepEqual(before, s) || r.EstimatedIncomes != 1 || r.WithinBudget != min(20, r.Maximum) {
				t.Fatal(cash, r, e)
			}
			if mode == "dated" && (r.Maximum != cash+1 || r.Boundary != "2032-03-15") {
				t.Fatal(r)
			}
			for extra := int64(0); extra <= 1; extra++ {
				c, e := s.Compare([]Change{{b.ID, yen(b.Spent + r.Maximum + extra)}})
				if e != nil {
					t.Fatal(e)
				}
				first := ""
				for _, d := range c.Proposed.Forecast.Days {
					if d.Closing < 0 {
						first = d.Date
						break
					}
				}
				if extra == 0 && first != "" || extra == 1 && (first == "" || first != r.Boundary) {
					t.Fatal(mode, cash, r, extra, first)
				}
			}
		}
	}
}
func TestRoomInfeasibleAndInvalid(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts, Fact{ID: "other", Category: "支払", Date: "2032-02-13", Yen: yen(-14), Confidence: "confirmed"}, Fact{ID: "missing", Category: "未確認", Date: "", Yen: nil, Confidence: "unknown"})
	q := RoomRequest{"v", "home"}
	r, e := s.SpendingLimit(q)
	if e != nil || r.Feasible || r.MinimumTotal != 4 || r.CurrentTotal != 24 || r.UnknownFacts != 1 || len(r.Deadlines) != 1 || r.Deadlines[0].Date != s.Start {
		t.Fatal(r, e)
	}
	if _, e = s.SpendingLimit(RoomRequest{"old", "home"}); e != ErrStale {
		t.Fatal(e)
	}
	if _, e = s.SpendingLimit(RoomRequest{"v", "missing"}); e != ErrChange {
		t.Fatal(e)
	}
	for _, p := range []string{"2032-02-12", "2032-04-01", ""} {
		s.Budgets[0].Payment = p
		if p == "" {
			s.Budgets[0].Mode = "unknown"
		}
		if _, e = s.SpendingLimit(q); e != ErrChange {
			t.Fatal(p, e)
		}
	}
}

func TestDailyRatesAfterPurchase(t *testing.T) {
	b := spendingBook(t)
	initial := b.Snapshot()
	purchase := Purchase{ID: "lunch", BudgetID: "f", Use: "2032-02-13", Label: "昼食", Method: "card", PaymentID: "card", Amount: 7}
	rev, err := b.ReviewFacts(Intake{Version: initial.Version, Purchase: &PurchaseChange{Purchase: purchase}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{rev.ID, rev.Version, "lunch"}); err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	room, err := s.SpendingLimit(RoomRequest{s.Version, "f"})
	if err != nil || room.Spent != 12 || room.Remaining != 23 || !reflect.DeepEqual(room.BudgetDaily, []DailyRate{{Start: "2032-02-13", End: "2032-02-15", Days: 3, Yen: 6}, {Start: "2032-02-16", End: "2032-02-16", Days: 1, Yen: 5}}) {
		t.Fatal(room, err)
	}
	before, _ := initial.Cashflow()
	after, _ := s.Cashflow()
	if !reflect.DeepEqual(before.Required, after.Required) || after.Planned.Days[3].Closing-before.Planned.Days[3].Closing != 7 {
		t.Fatal("card purchase counted twice")
	}
	if len(room.WithinDaily) == 0 || room.WithoutIncome == nil || len(room.WithoutIncome.WithinDaily) == 0 {
		t.Fatal(room)
	}
}

func TestDailyRatesBasisAndRounding(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-02-15", End: "2032-04-14", ForecastStart: "2032-02-28", AsOf: "2032-02-28T08:00:00+09:00", BalanceSource: "test", Opening: 5, Anchor: 15,
		Budgets: []Budget{{"food", "食費", "2032-02-15", "2032-03-01", 14, 6, "daily", ""}, {"next", "次期", "2032-03-15", "2032-03-17", 2, 0, "daily", ""}}}
	r, err := s.SpendingLimit(RoomRequest{"v", "food"})
	if err != nil || !reflect.DeepEqual(r.BudgetDaily, []DailyRate{{Start: "2032-02-28", End: "2032-02-29", Days: 2, Yen: 3}, {Start: "2032-03-01", End: "2032-03-01", Days: 1, Yen: 2}}) || !reflect.DeepEqual(r.WithinDaily, []DailyRate{{Start: "2032-02-28", End: "2032-03-01", Days: 3, Yen: 1}}) {
		t.Fatal(r, err)
	}
	v, err := s.Cashflow()
	if err != nil || v.Impact["2032-02-29"].Allocation != -3 || v.Impact["2032-03-01"].Allocation != -2 {
		t.Fatal(err, v.Impact)
	}
	next, err := s.SpendingLimit(RoomRequest{"v", "next"})
	if err != nil || next.Feasible || next.WithinDaily != nil || !reflect.DeepEqual(next.BudgetDaily, []DailyRate{{Start: "2032-03-15", End: "2032-03-16", Days: 2, Yen: 1}, {Start: "2032-03-17", End: "2032-03-17", Days: 1, Yen: 0}}) {
		t.Fatal(next, err)
	}
	s.Budgets[0].Spent = 15
	r, err = s.SpendingLimit(RoomRequest{"v", "food"})
	if err != nil || !reflect.DeepEqual(r.BudgetDaily, []DailyRate{{Start: "2032-02-28", End: "2032-03-01", Days: 3, Yen: 0}}) || !reflect.DeepEqual(r.WithinDaily, r.BudgetDaily) {
		t.Fatal(r, err)
	}
}
