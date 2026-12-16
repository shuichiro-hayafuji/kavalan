package application

import (
	"reflect"
	"slices"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestAllocateSpending(t *testing.T) {
	w := domain.Window{Start: "2032-02-28", End: "2032-03-01", Anchor: 15, Opening: 14}
	budgets := []domain.Budget{
		{ID: "food", Category: "食費", Start: w.Start, End: w.End, Mode: "daily", Limit: 11, Spent: 2},
		{ID: "a", Category: "日用品", Start: w.Start, End: w.End, Mode: "hold", Limit: 5, Spent: 1},
		{ID: "b", Category: "交際費", Start: w.Start, End: w.End, Mode: "dated", Payment: w.Start, Limit: 10, Spent: 3},
	}
	before := slices.Clone(budgets)
	reserve := int64(8)
	for _, tc := range []struct {
		first, second string
		reserve       *int64
		want          [2]int64
		short         int64
	}{
		{"a", "b", nil, [2]int64{4, 1}, 0},
		{"b", "a", nil, [2]int64{5, 0}, 0},
		{"a", "b", &reserve, [2]int64{8, 0}, 3},
	} {
		a, err := AllocateSpending(w, nil, budgets, tc.first, tc.second, tc.reserve)
		if err != nil || a.Shares[0].Amount != tc.want[0] || a.Shares[1].Amount != tc.want[1] || a.Funding.Total != tc.short {
			t.Fatal(tc, a, err)
		}
		if tc.short > 0 && a.Funding.Deadlines[0].Date != w.End {
			t.Fatal("deadline")
		}
		for i, d := range a.Forecast.Days {
			if d.Closing != 14-tc.want[0]-tc.want[1]-3*int64(i+1) {
				t.Fatal("daily", tc, d)
			}
		}
		for _, change := range a.Changes {
			if change.ID == "food" {
				t.Fatal("food changed")
			}
		}
		if !reflect.DeepEqual(budgets, before) {
			t.Fatal("mutated")
		}
	}
	plus := int64(10)
	early, err := AllocateSpending(w, []forecast.Event{{ID: "income", Date: w.Start, Yen: &plus}}, budgets, "a", "b", nil)
	if err != nil || early.Shares[1].Amount != 7 {
		t.Fatal("early", early, err)
	}
	late, err := AllocateSpending(w, []forecast.Event{{ID: "income", Date: w.End, Yen: &plus}}, budgets, "a", "b", nil)
	if err != nil || late.Shares[1].Amount != 4 || late.Full.Deadlines[0].Date != "2032-02-29" {
		t.Fatal("late", late, err)
	}
}
