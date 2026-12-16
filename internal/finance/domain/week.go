package domain

import "math"

type WeekBudget struct {
	Category, Start, End string
	WeekSpent, Remaining int64
}
type WeekUse struct {
	Date, Category, Label string
	Amount                int64
}
type WeekSpending struct {
	Count   int
	Spent   int64
	Budgets []WeekBudget
	Uses    []WeekUse
}

// WeeklySpending は利用日で集計し、口座の引き落としと定期支払いを加算しない。
func WeeklySpending(start, end string, budgets []Budget, purchases []Purchase, detail bool) (WeekSpending, error) {
	var out WeekSpending
	indexes := map[string]int{}
	if detail {
		for _, v := range budgets {
			if v.Start > end || v.End < start {
				continue
			}
			indexes[v.ID] = len(out.Budgets)
			out.Budgets = append(out.Budgets, WeekBudget{v.Category, v.Start, v.End, 0, v.Limit - v.Spent})
		}
	}
	for _, p := range purchases {
		if p.Use < start || p.Use > end {
			continue
		}
		if p.Amount <= 0 || p.Amount > math.MaxInt64-out.Spent {
			return WeekSpending{}, ErrPurchase
		}
		out.Spent += p.Amount
		out.Count++
		if detail {
			i, ok := indexes[p.BudgetID]
			if !ok {
				return WeekSpending{}, ErrPurchase
			}
			v := &out.Budgets[i]
			v.WeekSpent += p.Amount
			out.Uses = append(out.Uses, WeekUse{p.Use, v.Category, p.Label, p.Amount})
		}
	}
	return out, nil
}
