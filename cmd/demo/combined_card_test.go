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
		move := r.Funding[0].Moves[0]
		if move.BudgetID != "home" || move.Amount != 500 || move.Payment != "2032-04-17" || move.Fee != int64(10-10*i) || r.Funding[0].Current.Total != r.Proposals[0].Result.Impact.Proposed.Total {
			t.Fatal(i, r.Text)
		}
	}
}
