package application

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
	"testing"
)

func TestProjectIsolated(t *testing.T) {
	w := domain.Window{Start: "2032-02-15", End: "2032-02-15", Anchor: 15, Opening: 50}
	v, n := int64(-10), int64(15)
	base := []forecast.Event{{ID: "paid", Date: w.Start, Yen: &v}, {ID: "guard"}}
	budgets := []domain.Budget{{ID: "b", Category: "food", Start: w.Start, End: w.End, Limit: 20, Mode: "daily"}}
	trial, _, err := Project(w, base[:1], budgets, []domain.Change{{ID: "b", Limit: &n}}, nil)
	if err != nil || trial.Days[0].Closing != 25 {
		t.Fatal(trial, err)
	}
	current, _, err := Project(w, base[:1], budgets, nil, nil)
	if err != nil || current.Days[0].Closing != 20 || base[1].ID != "guard" || budgets[0].Limit != 20 || v != -10 || n != 15 {
		t.Fatal(current, err)
	}
}
