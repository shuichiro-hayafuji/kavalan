package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type PolicyChange domain.PolicyChange
type PolicyWindow = domain.PolicyWindow
type PolicySpan = domain.PolicySpan

func (s Snapshot) savedPolicies() domain.Policies {
	return domain.Policies{Windows: s.PolicyWindows, Period: s.Policies, Default: s.DefaultPolicies}
}

func (s Snapshot) policySpan(b Budget, day string) PolicySpan {
	span, _ := s.savedPolicies().Effective(domain.Budget(b), day)
	return span
}

func (s Snapshot) policyAt(b Budget, day string) (string, string) {
	span, scope := s.savedPolicies().Effective(domain.Budget(b), day)
	return span.Text, scope
}

func (s *Snapshot) policy(c PolicyChange) (string, string, int, error) {
	for _, b := range s.Budgets {
		if b.ID != c.BudgetID {
			continue
		}
		values := s.savedPolicies()
		before, after, n, err := values.Edit(domain.PolicyChange(c), domain.Budget(b), s.Start, s.End)
		if err != nil {
			return "", "", 0, ErrCandidate
		}
		s.PolicyWindows, s.Policies, s.DefaultPolicies = values.Windows, values.Period, values.Default
		return before, after, n, nil
	}
	return "", "", 0, ErrCandidate
}

// policyPeriod は検索日に該当する一つの予算に限定し、基準日より前の方針は含めない。
func (s Snapshot) policyPeriod(q Query) (Selection, error) {
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	if q.Start != q.End {
		return Selection{}, ErrCandidate
	}
	b, spans, err := s.savedPolicies().PeriodAt(s.projectionWindow(), s.projectionBudgets(), q.Category, q.Start)
	if err != nil {
		return Selection{}, ErrCandidate
	}
	if b != nil {
		r.Budgets = []Budget{Budget(*b)}
		r.Remaining = map[string]int64{b.ID: b.Limit - b.Spent}
		r.PolicySpans = spans
		r.Start, r.End = spans[0].Start, spans[len(spans)-1].End
	}
	return r, nil
}
