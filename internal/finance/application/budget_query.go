package application

import (
	"errors"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type BudgetRef struct{ ID, Category string }
type BudgetSelection struct {
	Refs                   []BudgetRef
	Budgets                []domain.Budget
	Policies, PolicyScopes map[string]string
	Remaining              map[string]int64
}

type BudgetQuery struct{ Kind, Start, End, Category string }

// Select は予算候補の照会と金額の照会を区別し、指定日に有効な方針だけを返す。
func (q BudgetQuery) Select(budgets []domain.Budget, policies domain.Policies, since string) (BudgetSelection, error) {
	var r BudgetSelection
	match := func(category string) bool { return q.Category == "" || category == q.Category }
	switch q.Kind {
	case "budget_refs":
		if q.Start != q.End {
			return BudgetSelection{}, errors.New("予算の検索日を一つ指定してください")
		}
		for _, b := range budgets {
			if match(b.Category) && b.Start <= q.Start && b.End >= q.Start {
				r.Refs = append(r.Refs, BudgetRef{b.ID, b.Category})
			}
		}
	case "budgets", "policies":
		if q.Kind == "policies" {
			if strings.TrimSpace(q.Category) == "" || q.Start != q.End || q.Start < since {
				return BudgetSelection{}, errors.New("方針は費目と対象日を一つずつ指定してください")
			}
			r.Policies = map[string]string{}
			r.PolicyScopes = map[string]string{}
			r.Remaining = map[string]int64{}
		}
		r.Budgets = []domain.Budget{}
		for _, b := range budgets {
			if !match(b.Category) || b.Start > q.End || b.End < q.Start {
				continue
			}
			r.Budgets = append(r.Budgets, b)
			if q.Kind != "policies" {
				continue
			}
			r.Remaining[b.ID] = b.Limit - b.Spent
			span, scope := policies.Effective(b, q.Start)
			if scope != "" {
				r.PolicyScopes[b.ID] = scope
			}
			if span.Text != "" {
				r.Policies[b.ID] = span.Text
			}
		}
	default:
		return BudgetSelection{}, errors.New("予算の照会種別が不正です")
	}
	return r, nil
}
