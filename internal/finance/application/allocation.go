package application

import (
	"math"
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type Share struct {
	Budget                     domain.Budget
	Amount, Remaining, Maximum int64
	Feasible                   bool
}

type SpendingAllocation struct {
	Shares        [2]Share
	Funding, Full domain.FundingPlan
	Forecast      forecast.Report
	Undated       int
	Changes       []domain.Change
	OverLimit     bool
}

// AllocateSpending は他の費目を維持したまま優先順に残額を割り当てる。
// 指定された確保額は不足が出ても減らさず、必要な追加手取りを示す。
func AllocateSpending(w domain.Window, base []forecast.Event, budgets []domain.Budget, priority, second string, reserve *int64) (SpendingAllocation, error) {
	var result SpendingAllocation
	if priority == "" || second == "" || priority == second || reserve != nil && (*reserve < 0 || *reserve > 999999999) {
		return result, domain.ErrChange
	}
	indexes := [2]int{-1, -1}
	for i, b := range budgets {
		if b.ID == priority {
			indexes[0] = i
		}
		if b.ID == second {
			indexes[1] = i
		}
	}
	if indexes[0] < 0 || indexes[1] < 0 {
		return result, domain.ErrChange
	}
	trial := slices.Clone(budgets)
	trial[indexes[1]].Limit = trial[indexes[1]].Spent
	for j, i := range indexes {
		b := budgets[i]
		trial[i] = b
		room, err := SpendingLimit(w, base, trial, b.ID, "")
		if err != nil {
			return SpendingAllocation{}, err
		}
		amount := room.WithinBudget
		if j == 0 && reserve != nil {
			amount = *reserve
		}
		if amount > math.MaxInt64-b.Spent {
			return SpendingAllocation{}, domain.ErrChange
		}
		limit := b.Spent + amount
		trial[i].Limit = limit
		result.Shares[j] = Share{Budget: b, Amount: amount, Remaining: max(0, b.Limit-b.Spent), Maximum: room.Maximum, Feasible: room.Feasible}
		if limit == max(b.Limit, b.Spent) {
			continue
		}
		if limit > 999999999 {
			result.Changes = nil
			result.OverLimit = true
		} else if !result.OverLimit {
			result.Changes = append(result.Changes, domain.Change{ID: b.ID, Limit: &limit})
		}
	}
	final, undated, err := Project(w, base, trial, nil, nil)
	if err != nil {
		return SpendingAllocation{}, err
	}
	result.Forecast = final
	result.Funding = domain.Summarize(final, "")
	result.Undated = len(undated)
	// 使い切る場合との比較でも、本人が指定した確保額を維持する。
	trial[indexes[1]] = budgets[indexes[1]]
	if reserve == nil {
		trial[indexes[0]] = budgets[indexes[0]]
	}
	full, _, err := Project(w, base, trial, nil, nil)
	if err != nil {
		return SpendingAllocation{}, err
	}
	result.Full = domain.Summarize(full, "")
	return result, nil
}
