package consult

// ActivityBudgets は依頼された日の費目と残額だけを返す。明細や方針は渡さない。
func (b *Book) ActivityBudgets(date string) map[string]int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state.activityBudgets(date)
}

func (s *Snapshot) activityBudgets(date string) map[string]int64 {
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

// WithActivityBudgets は同じ版の予算で翌週案を再計算し、選択を保存するまで更新を待たせる。
// 関数内からBookを再度呼ばず、日別の読み取り関数は終了後に保持しない。
func (b *Book) WithActivityBudgets(run func(string, func(string) map[string]int64) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return run(b.state.Version, b.state.activityBudgets)
}
