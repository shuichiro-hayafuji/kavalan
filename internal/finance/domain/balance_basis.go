package domain

// BalanceBasis は予測に含む見込みと、除外・未設定の件数を区別する。
type BalanceBasis struct {
	Through                                                                string `json:",omitempty"`
	EstimatedIncome, EstimatedExpense, Unknown, BudgetGaps, UndatedBudgets int
	UnknownBreakdown                                                       RoomUnknown
}

func (b BalanceBasis) Provisional() bool {
	return b.Through == "" || b.EstimatedIncome > 0 || b.EstimatedExpense > 0 || b.Unknown > 0 || b.BudgetGaps > 0 || b.UndatedBudgets > 0
}

// BalanceThrough は照会開始日より前に期首残高に入った見込みも対象にする。
func (w Window) BalanceThrough(end string, entries []Entry, budgets []Budget, undated map[string]int64, gaps int) BalanceBasis {
	if end == "" {
		return BalanceBasis{}
	}
	b := BalanceBasis{Through: end, BudgetGaps: gaps}
	for _, f := range entries {
		if f.Confidence != "estimated" || f.Date < w.Start || f.Date > end || f.Included || f.Linked || f.Yen == nil {
			continue
		}
		if *f.Yen > 0 {
			b.EstimatedIncome++
		} else if *f.Yen < 0 {
			b.EstimatedExpense++
		}
	}
	b.Unknown, b.UnknownBreakdown = w.UnknownThrough(entries, end)
	for _, v := range budgets {
		if v.Start <= end && undated[v.ID] > 0 {
			b.UndatedBudgets++
		}
	}
	return b
}
