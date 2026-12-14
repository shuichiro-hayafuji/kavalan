package consult

// ActivityBudgets は依頼された日の費目と残額だけを返す。明細や方針は渡さない。
func (b *Book) ActivityBudgets(date string) map[string]int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := &b.state
	if !validDay(date) || date < s.since() || date > s.End {
		return nil
	}
	balances := map[string]int64{}
	seen := map[string]bool{}
	for _, v := range s.Budgets {
		if date < v.Start || date > v.End {
			continue
		}
		if seen[v.Category] {
			delete(balances, v.Category)
			continue
		}
		seen[v.Category] = true
		balances[v.Category] = v.Limit - v.Spent
	}
	return balances
}
