package consult

import "slices"

type expenseRequest struct {
	Version, Payment, Through string
	Yen                       int64
}

// 同じ質問で比較するのは同一支払日・期限の代替案に限る。
func (q expenseRequest) resolve(s Snapshot, prior, current expenseTrial, balance balanceContext, results []expenseSummary) (expenseTrial, error) {
	if q.Version != s.Version {
		return expenseTrial{}, ErrStale
	}
	if slices.ContainsFunc(results, func(v expenseSummary) bool { return v.amount == q.Yen }) {
		return expenseTrial{}, ErrStep
	}
	x := expenseTrial{label: "臨時支出", day: q.Payment, end: q.Through, amount: q.Yen}
	if q.Payment == "" && q.Through == "" {
		if len(results) > 0 {
			x = current
		} else {
			x = prior
		}
		if !x.valid(s) {
			return expenseTrial{}, ErrStep
		}
		x.amount = q.Yen
	}
	if !x.valid(s) {
		return expenseTrial{}, ErrStep
	}
	if len(balance.Ends) > 0 && !slices.Contains(balance.Ends, x.end) {
		return expenseTrial{}, ErrStep
	}
	if len(results) > 0 && (x.day != current.day || x.end != current.end) {
		return expenseTrial{}, ErrStep
	}
	return x, nil
}
