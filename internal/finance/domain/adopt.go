package domain

type BudgetRevision struct {
	ID            string
	Before, After int64
}

// ApplyRevisions は全件が元の限度額と一致し、実績を下回らない場合だけ反映する。
func ApplyRevisions(budgets []Budget, changes []BudgetRevision) bool {
	if len(changes) == 0 {
		return false
	}
	index := make(map[string]int, len(budgets))
	for i, b := range budgets {
		if _, exists := index[b.ID]; exists || b.ID == "" {
			return false
		}
		index[b.ID] = i
	}
	positions := make([]int, len(changes))
	for j, c := range changes {
		i, ok := index[c.ID]
		if !ok || budgets[i].Limit != c.Before || c.After < budgets[i].Spent {
			return false
		}
		positions[j] = i
		delete(index, c.ID)
	}
	for j, i := range positions {
		budgets[i].Limit = changes[j].After
	}
	return true
}
