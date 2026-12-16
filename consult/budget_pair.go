package consult

import (
	"math"
	"strings"
	"time"
)

// BudgetTotals の実績は利用日の予算に計上済み。引落額は加算しない。
type BudgetTotals struct {
	Limit, Spent, Remaining int64
}

type PeriodBudget struct {
	Start, End string
	BudgetTotals
	Policies []PolicySpan
}

type BudgetPair struct {
	Category      string
	Current, Next *PeriodBudget
	Delta         *BudgetTotals
	Missing       string
}

func (s Snapshot) periodBudget(day, category string) (*PeriodBudget, error) {
	r, e := s.policyPeriod(Query{Kind: "policy_period", Start: day, End: day, Category: category})
	if e != nil || len(r.Budgets) == 0 {
		return nil, e
	}
	b := r.Budgets[0]
	if b.Limit < 0 || b.Spent < 0 {
		return nil, ErrCandidate
	}
	return &PeriodBudget{b.Start, b.End, BudgetTotals{b.Limit, b.Spent, r.Remaining[b.ID]}, r.PolicySpans}, nil
}

func (s Snapshot) budgetPair(q Query) (Selection, error) {
	if q.Start != s.since() || q.End != q.Start || strings.TrimSpace(q.Category) == "" {
		return Selection{}, ErrCandidate
	}
	pair := &BudgetPair{Category: q.Category}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End, BudgetPair: pair}
	a, e := s.periodBudget(q.Start, q.Category)
	if e != nil {
		return Selection{}, e
	}
	if a == nil {
		pair.Missing = "今月の予算は未登録です。"
		return r, nil
	}
	pair.Current = a
	r.End = min(s.End, a.End)
	if a.End >= s.End {
		pair.Missing = "翌月は見通しの対象外です。"
		return r, nil
	}
	end, e := time.Parse(time.DateOnly, a.End)
	if e != nil {
		return Selection{}, ErrCandidate
	}
	day := end.AddDate(0, 0, 1).Format(time.DateOnly)
	r.End = day
	b, e := s.periodBudget(day, q.Category)
	if e != nil {
		return Selection{}, e
	}
	if b == nil {
		pair.Missing = "翌月の予算は未登録です。"
		return r, nil
	}
	if b.Start != day {
		return Selection{}, ErrCandidate
	}
	pair.Next = b
	r.End = min(s.End, b.End)
	if (a.Remaining < 0 && b.Remaining > math.MaxInt64+a.Remaining) || (a.Remaining > 0 && b.Remaining < math.MinInt64+a.Remaining) {
		return Selection{}, ErrCandidate
	}
	pair.Delta = &BudgetTotals{b.Limit - a.Limit, b.Spent - a.Spent, b.Remaining - a.Remaining}
	return r, nil
}
