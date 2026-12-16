package consult

import (
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type PolicyChange domain.PolicyChange
type PolicyWindow = domain.PolicyWindow
type PolicySpan domain.PolicySpan

func (s Snapshot) savedPolicies() domain.Policies {
	return domain.Policies{Windows: s.PolicyWindows, Period: s.Policies, Default: s.DefaultPolicies}
}

func (s Snapshot) policyAt(b Budget, day string) (string, string) {
	span, scope := s.effectivePolicy(b, day)
	return span.Text, scope
}

func (s Snapshot) effectivePolicy(b Budget, day string) (PolicySpan, string) {
	span, scope := s.savedPolicies().Effective(domain.Budget(b), day)
	return PolicySpan(span), scope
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
	if q.Start != q.End || q.Start < s.since() || strings.TrimSpace(q.Category) == "" {
		return Selection{}, ErrCandidate
	}
	for _, b := range s.Budgets {
		if b.Category != q.Category || b.Start > q.Start || b.End < q.Start {
			continue
		}
		if len(r.Budgets) > 0 {
			return Selection{}, ErrCandidate
		}
		r.Budgets = []Budget{b}
		r.Remaining = map[string]int64{b.ID: b.Limit - b.Spent}
		r.Start = max(s.since(), b.Start)
		r.End = min(s.End, b.End)
		start, end, e := dates(r.Start, r.End)
		if e != nil {
			return Selection{}, ErrCandidate
		}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			span, _ := s.effectivePolicy(b, d.Format(time.DateOnly))
			if n := len(r.PolicySpans); n > 0 {
				last := &r.PolicySpans[n-1]
				if span.Text == last.Text && span.Pause == last.Pause {
					last.End = span.End
					continue
				}
			}
			r.PolicySpans = append(r.PolicySpans, span)
		}
	}
	return r, nil
}
