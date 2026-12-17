package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestEvidenceGroups(t *testing.T) {
	sel := FactSelection{Facts: []domain.Fact{{ID: "first"}, {ID: "csv"}, {ID: "second"}, {ID: "pair"}, {ID: "alone"}}, Links: []FactLink{{Scheduled: "alone"}, {Scheduled: "pair", CSV: "csv"}}, Excluded: map[string]string{"pair": "照合済み"}}
	rows := sel.Evidence()
	if len(rows) != 5 || rows[0].Group != 1 || !rows[0].Outside || rows[0].Fact.ID != "alone" || rows[1].Group != 2 || rows[1].Role != "予定" || rows[1].Reason != "照合済み" || rows[2].Role != "明細" || rows[2].Group != 2 || rows[2].Outside || rows[3].Fact.ID != "first" || rows[4].Fact.ID != "second" {
		t.Fatal(rows)
	}
}
