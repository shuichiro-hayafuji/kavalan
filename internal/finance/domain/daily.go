package domain

import "github.com/shuichiro-hayafuji/kavalan/forecast"

// DailyImpact の出金と予算は負の円額。補填の試算は残高に含めない。
type DailyImpact struct {
	RequiredOpening, PlannedOpening int64
	Income, Expense, Allocation     int64
	BeforeAllocation                int64
	RequiredPrior, PlannedPrior     int64
}

type DailyImpacts map[string]DailyImpact

func (rows DailyImpacts) Record(date string, yen *int64, budget, excluded bool) {
	if excluded || yen == nil {
		return
	}
	d := rows[date]
	switch {
	case budget:
		d.Allocation += *yen
	case *yen > 0:
		d.Income += *yen
	default:
		d.Expense += *yen
	}
	rows[date] = d
}

// Complete は期をまたいで前日までの補填額を引き継ぐ。補填額は残高に含めない。
func (rows DailyImpacts) Complete(opening int64, base, budgeted []forecast.Day) error {
	if rows == nil || len(base) != len(budgeted) {
		return ErrChange
	}
	for i := range base {
		if base[i].Date != budgeted[i].Date {
			return ErrChange
		}
	}
	required, planned := opening, opening
	var requiredPrior, plannedPrior int64
	for i, p := range budgeted {
		r := base[i]

		d := rows[p.Date]
		d.RequiredOpening, d.PlannedOpening = required, planned
		d.RequiredPrior, d.PlannedPrior = requiredPrior, plannedPrior
		// 前日までの予算を含めたまま、今日の予算のみを差し引く前の残高。
		d.BeforeAllocation = p.Closing - d.Allocation
		rows[p.Date] = d
		required, planned = r.Closing, p.Closing
		requiredPrior += r.Additional
		plannedPrior += p.Additional
	}
	return nil
}
