package application

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestBudgetDisclosure(t *testing.T) {
	const day = "2032-02-15"
	b := []domain.Budget{{ID: "f", Category: "食費", Start: day, End: day, Limit: 3, Spent: 5}}
	p := domain.Policies{Period: map[string]string{"f": "優先"}}
	q := BudgetQuery{"budget_refs", day, day, "食費"}
	cand, err := q.Select(b, p, day)
	if err != nil || len(cand.Refs) != 1 || cand.Refs[0].ID != "f" || cand.Budgets != nil || cand.Remaining != nil || cand.Policies != nil || cand.PolicyScopes != nil {
		t.Fatal(cand, err)
	}
	q.Kind = "policies"
	if _, err = q.Select(b, p, "2032-02-16"); err == nil {
		t.Fatal("基準日前の方針を開示")
	}
	rows, err := q.Select(b, p, day)
	if err != nil || rows.Remaining["f"] != -2 || rows.Policies["f"] != "優先" || rows.PolicyScopes["f"] != "この予算期間" {
		t.Fatal(rows, err)
	}
}
