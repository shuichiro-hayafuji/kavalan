package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"testing"
)

func TestCombinedCard(t *testing.T) {
	var thread consult.Thread
	for i, q := range []string{"交際費を22000円にして、日用品のうち500円を4月17日のカード引落に回すと、手数料10円", "手数料なし"} {
		r, e := thread.Discuss(t.Context(), sample(), uint64(i), q, simulate)
		if e != nil || len(r.Proposals) != 1 || len(r.Funding) != 1 || len(r.Funding[0].Moves) != 1 {
			t.Fatal(i, e, r.Text)
		}
		if w := r.Funding[0].CardRelief; len(w) != 1 || w[0].Start != "2032-04-10" || w[0].Initial != 500 || w[0].Ends != "" {
			t.Fatal(w)
		}
		change := r.Proposals[0].Result.Impact.FirstIncrease
		if change == nil || change.Date != "2032-04-10" || change.Extra != 300 || r.Funding[0].FirstIncrease != nil {
			t.Fatal(change, r.Funding[0].FirstIncrease)
		}
		move := r.Funding[0].Moves[0]
		if move.BudgetID != "home" || move.Amount != 500 || move.Payment != "2032-04-17" || move.Fee != int64(10-10*i) || r.Funding[0].Current.Total != r.Proposals[0].Result.Impact.Proposed.Total {
			t.Fatal(i, r.Text)
		}
	}
}

func TestSeparateCardFeeDeadline(t *testing.T) {
	var thread consult.Thread
	s := sample()
	if _, err := thread.Discuss(t.Context(), s, 0, "食費は維持して、交際費を22000円に", simulate); err != nil {
		t.Fatal(err)
	}
	r, err := thread.Discuss(t.Context(), s, 1, "この案で日用品のうち500円を4月12日のカード引落に回すと、手数料10円", nil)
	if err != nil || len(r.Proposals) != 1 || len(r.Funding) != 1 {
		t.Fatal(err, r.Text)
	}
	if w := r.Funding[0].CardRelief; len(w) != 1 || w[0].Start != "2032-04-10" || w[0].Ends != "2032-04-12" {
		t.Fatal(w)
	}
	budget, card := r.Proposals[0].Result.Impact.FirstIncrease, r.Funding[0].FirstIncrease
	if budget == nil || budget.Date != "2032-04-10" || budget.Extra != 300 || card == nil || card.Date != "2032-04-12" || card.Extra != 10 {
		t.Fatal(budget, card)
	}
}
