package domain

type MealBudget struct {
	ID, Start, End string
	Remaining      int64
}

// MealBudgets は購入日で絞り込む前の候補を返す。同じ日に複数ある場合も自動で選ばない。
func MealBudgets(budgets []Budget) []MealBudget {
	out := []MealBudget{}
	for _, b := range budgets {
		if b.Category == "食費" {
			out = append(out, MealBudget{ID: b.ID, Start: b.Start, End: b.End, Remaining: b.Limit - b.Spent})
		}
	}
	return out
}
