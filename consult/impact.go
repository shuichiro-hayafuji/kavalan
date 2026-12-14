package consult

// Impact は補填を実際の入金に含めず、全期間で比較する。
type Impact struct {
	Through           string
	Current, Proposed Coverage
	Payments          []BudgetPayment
	EstimatedIncomes  int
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
	plan := summarizeFunding(s.Forecast, "")
	c := Coverage{Total: plan.Total}
	if len(plan.Deadlines) > 0 {
		c.FirstDeadline = plan.Deadlines[0].Date
	}
	return c
}

func (s Snapshot) impact(c Comparison) Impact {
	r := Impact{Through: s.End, Current: coverage(c.Current), Proposed: coverage(c.Proposed), EstimatedIncomes: len(s.estimatedIncome(s.since(), s.End, ""))}
	changed := map[string]bool{}
	for _, d := range c.Differences {
		changed[d.ID] = true
	}
	for _, b := range s.Budgets {
		if !changed[b.ID] || b.Mode != "dated" {
			continue
		}
		date := max(b.Payment, s.since())
		r.Payments = append(r.Payments, BudgetPayment{ID: b.ID, Date: date, Outside: date > s.End})
	}
	return r
}
