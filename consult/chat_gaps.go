package consult

import "fmt"

// BudgetCheck は画面でだけ使う。モデルへの自動通知には区間数だけを使う。
type BudgetCheck struct {
	Scope string
	Gaps  []BudgetGap
}
type GapCounts struct {
	Current  int
	Proposed *int `json:",omitempty"`
}

// 期間途中の空白も返す。新規登録できる期間全体を返す Slots とは区別する。
func (s Snapshot) categoryGaps(q Query) []BudgetGap {
	subset := s
	subset.ForecastStart = q.Start
	subset.End = q.End
	subset.Budgets = nil
	for _, b := range s.Budgets {
		if b.Category == q.Category && b.Start <= q.End && b.End >= q.Start {
			subset.Budgets = append(subset.Budgets, b)
		}
	}
	gaps := subset.budgetGaps()
	for i := range gaps {
		gaps[i].Category = q.Category
	}
	return gaps
}

// 予算額の変更だけでは設定済み期間は変わらない。新規追加した期間だけを重ねる。
func (s Snapshot) withAddedPeriods(rows []Difference) (Snapshot, bool) {
	added := false
	for _, d := range rows {
		if d.New == nil {
			continue
		}
		if !added {
			s.Budgets = append([]Budget(nil), s.Budgets...)
			added = true
		}
		s.Budgets = append(s.Budgets, Budget{Category: d.Category, Start: d.Start, End: d.End})
	}
	return s, added
}

func (s Snapshot) gapCounts(rows []Difference) *GapCounts {
	c := &GapCounts{Current: len(s.budgetGaps())}
	if draft, ok := s.withAddedPeriods(rows); ok {
		n := len(draft.budgetGaps())
		c.Proposed = &n
	}
	return c
}

func (s Snapshot) checkChatBudgets(r *Reply) {
	if r.allocation == nil && !r.stopCompared && len(r.Rooms)+len(r.Proposals)+len(r.Funding)+len(r.Advice) == 0 {
		return
	}
	r.FactWindows = s.factWindows(r)
	if len(r.Rooms) == 1 && r.Rooms[0].Draft && r.newWait != nil {
		draft, _ := s.withAddedPeriods(r.newWait.rows)
		if gaps := draft.budgetGaps(); len(gaps) > 0 {
			r.BudgetChecks = []BudgetCheck{{"未保存の案", gaps}}
		}
		return
	}
	end := ""
	for _, f := range r.Funding {
		if f.Through == "" {
			end = ""
			break
		}
		end = max(end, f.Through)
	}
	current := s.budgetGapsThrough(end)
	if len(current) > 0 {
		r.BudgetChecks = append(r.BudgetChecks, BudgetCheck{"現行予算", current})
	}
	for i, p := range r.Proposals {
		draft, ok := s.withAddedPeriods(p.Result.Differences)
		if !ok {
			continue
		}
		gaps := draft.budgetGaps()
		if len(current) == 0 && len(gaps) == 0 {
			continue
		}
		name := "変更案"
		if len(r.Proposals) > 1 {
			name = fmt.Sprintf("%d案目", i+1)
		}
		r.BudgetChecks = append(r.BudgetChecks, BudgetCheck{name, gaps})
	}
}

// 引落日の後から予算が始まる費目も、引落日までの未設定期間を示す。
func (s Snapshot) budgetGapsThrough(end string) []BudgetGap {
	current := s.budgetGaps()
	if end == "" || end == s.End {
		return current
	}
	gaps := current[:0]
	for _, gap := range current {
		if gap.Start <= end {
			gap.End = min(gap.End, end)
			gaps = append(gaps, gap)
		}
	}
	return gaps
}
