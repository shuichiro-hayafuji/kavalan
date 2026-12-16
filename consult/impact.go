package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/application"

// Impact は補填を実際の入金に含めず、全期間で比較する。
type Impact struct {
	FirstIncrease              *FundingIncrease `json:",omitempty"`
	FirstIncreaseWithoutIncome *FundingIncrease `json:",omitempty"`
	Unknown                    RoomUnknown
	Through                    string
	Current, Proposed          Coverage
	Payments                   []BudgetPayment
	EstimatedIncomes           int
	WithoutIncome              *CoveragePair
}

type CoveragePair struct {
	Current, Proposed Coverage
}

type Coverage struct {
	Total         int64
	FirstDeadline string
}

type BudgetPayment struct {
	ID, Date string
	Outside  bool
}

func coverage(s Scenario) Coverage {
	return planCoverage(summarizeFunding(s.Forecast, ""))
}

func planCoverage(plan FundingPlan) Coverage {
	c := Coverage{Total: plan.Total}
	if len(plan.Deadlines) > 0 {
		c.FirstDeadline = plan.Deadlines[0].Date
	}
	return c
}

func (s Snapshot) impact(c Comparison) Impact {
	a, b, increase := application.CompareFunding(c.Current.Forecast, c.Proposed.Forecast, "")
	r := Impact{
		Through: s.End, Current: planCoverage(a), Proposed: planCoverage(b),
		EstimatedIncomes: len(s.estimatedIncome(s.since(), s.End, "")),
		FirstIncrease:    increase,
	}
	_, r.Unknown = s.unknownCounts()
	r.Payments = s.changedPayments(c.Differences)
	return r
}

func (s Snapshot) changedPayments(diffs []Difference) []BudgetPayment {
	var payments []BudgetPayment
	changed := map[string]bool{}
	for _, d := range diffs {
		changed[d.ID] = true
	}
	for _, b := range s.Budgets {
		if !changed[b.ID] || b.Mode != "dated" {
			continue
		}
		date := max(b.Payment, s.since())
		payments = append(payments, BudgetPayment{ID: b.ID, Date: date, Outside: date > s.End})
	}
	return payments
}
