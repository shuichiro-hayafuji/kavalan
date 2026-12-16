package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestSpendingLimitSearch(t *testing.T) {
	w := domain.Window{Start: "2032-02-27", End: "2032-03-01", Anchor: 15}
	for _, mode := range []string{"daily", "dated", "hold"} {
		b := domain.Budget{ID: "b", Category: "food", Start: w.Start, End: "2032-02-29", Limit: 9, Spent: 1, Mode: mode}
		if mode == "dated" {
			b.Payment = b.End
		}
		for cash := int64(0); cash <= 10; cash++ {
			w.Opening = cash
			plus, minus := int64(5), int64(-3)
			base := []forecast.Event{{ID: "in", Date: "2032-02-28", Yen: &plus}, {ID: "out", Date: w.End, Yen: &minus}}
			for _, events := range [][]forecast.Event{base, base[1:]} {
				r, err := SpendingLimit(w, events, []domain.Budget{b}, b.ID, w.End)
				if err != nil {
					t.Fatal(err)
				}
				for amount := int64(0); amount <= 16; amount++ {
					trial := b
					trial.Limit = b.Spent + amount
					report, _, err := Project(w, events, []domain.Budget{trial}, nil, nil)
					if err != nil {
						t.Fatal(err)
					}
					first := ""
					for _, d := range report.Days {
						if d.Closing < 0 {
							first = d.Date
							break
						}
					}
					if (first == "") != (r.Feasible && amount <= r.Maximum) || r.Feasible && amount == r.Maximum+1 && first != r.Boundary {
						t.Fatal(mode, cash, amount, r, first)
					}
				}
			}
		}
	}
}

func TestRoomRisk(t *testing.T) {
	w := domain.Window{Start: "2032-02-15", End: "2032-02-15", Anchor: 15}
	b := domain.Budget{ID: "b", Category: "food", Start: w.Start, End: w.End, Limit: 7, Mode: "daily"}
	plus, minus := int64(9), int64(-5)
	base := []forecast.Event{{ID: "in", Date: w.Start, Yen: &plus}, {ID: "out", Date: w.End, Yen: &minus}}
	r, err := SpendingLimit(w, base, []domain.Budget{b}, b.ID, "")
	if err != nil || r.Maximum != 4 || r.WithinBudget != 4 || r.DebitRisk == nil || r.DebitRisk.Date != w.Start || r.DebitRisk.Additional != 9 {
		t.Fatal(r, err)
	}
	r, err = SpendingLimit(w, base[1:], []domain.Budget{b}, b.ID, "2032-02-16")
	if err != nil || r.Feasible || r.MinimumTotal != 5 || r.BeforeAvailable != 5 || r.CurrentTotal != 12 {
		t.Fatal(r, err)
	}
}
