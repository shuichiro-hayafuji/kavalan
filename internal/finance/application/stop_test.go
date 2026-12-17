package application

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
	"testing"
)

func TestCompareStopIsolated(t *testing.T) {
	w := domain.Window{Start: "2032-02-15", End: "2032-02-16", Anchor: 15, Opening: 4}
	income, charge, other := int64(10), int64(-7), int64(-9)
	base := []forecast.Event{{ID: "fact/pay", Date: w.Start, Yen: &income}, {ID: "fact/sub", Date: w.End, Yen: &charge}, {ID: "fact/bill", Date: w.End, Yen: &other}}
	omit := map[string]bool{"fact/sub": true}
	estimates := []domain.Fact{{ID: "pay", Date: w.Start, Yen: &income, Confidence: "estimated"}}
	r, err := CompareStop(w, base, nil, omit, estimates)
	if err != nil {
		t.Fatal(err)
	}
	if r.Before.Closing != -2 || r.After.Closing != 5 || r.Before.Funding != 2 || r.After.FirstGap != nil {
		t.Fatal(r.Before, r.After)
	}
	n := r.WithoutIncome
	if n == nil || n.Count != 1 || n.Before.Closing != -12 || n.After.Closing != -5 || n.After.Funding != 5 || n.After.FirstGap == nil || n.FirstIncrease == nil {
		t.Fatal(n)
	}
	again, err := CompareStop(w, base, nil, omit, nil)
	if err != nil || again.WithoutIncome != nil || again.Before.Closing != -2 || again.After.Closing != 5 || base[0].Yen != &income || base[1].Yen != &charge {
		t.Fatal(err, again, base)
	}
}

func TestStopBeforeSameDayDeposit(t *testing.T) {
	w := domain.Window{Start: "2032-02-15", End: "2032-02-16", Anchor: 15, Opening: 4}
	income, charge := int64(10), int64(-7)
	base := []forecast.Event{{ID: "fact/pay", Date: w.Start, Yen: &income}, {ID: "fact/sub", Date: w.Start, Yen: &charge}}
	r, err := CompareStop(w, base, nil, map[string]bool{"fact/sub": true}, nil)
	if err != nil || !r.Before.DebitRisk || r.Before.FirstGap != nil || r.After.DebitRisk {
		t.Fatal(err, r.Before, r.After)
	}
}
