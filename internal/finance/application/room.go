package application

import (
	"math"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type SpendingRoom struct {
	domain.RoomLimit
	BeforeAvailable int64
	UndatedBudgets  int
}

// SpendingLimit は現状、支出ゼロ、上限額の順に同じ予測条件で比較する。
func SpendingLimit(w domain.Window, base []forecast.Event, budgets []domain.Budget, id, available string) (SpendingRoom, error) {
	var target domain.Budget
	for _, b := range budgets {
		if b.ID == id {
			target = b
			break
		}
	}
	period, err := w.RoomPeriod(target)
	if err != nil {
		return SpendingRoom{}, err
	}
	normal, _, err := Project(w, base, budgets, nil, nil)
	if err != nil {
		return SpendingRoom{}, err
	}
	trial := func(amount int64) (forecast.Report, map[string]int64, error) {
		if amount > math.MaxInt64-target.Spent {
			return forecast.Report{}, nil, domain.ErrChange
		}
		limit := target.Spent + amount
		return Project(w, base, budgets, []domain.Change{{ID: id, Limit: &limit}}, nil)
	}
	zero, undated, err := trial(0)
	if err != nil {
		return SpendingRoom{}, err
	}
	current := domain.Summarize(normal, "")
	minimum := domain.Summarize(zero, available)
	r := SpendingRoom{BeforeAvailable: minimum.BeforeAvailable, UndatedBudgets: len(undated)}
	r.CurrentTotal, r.MinimumTotal, r.Deadlines = current.Total, minimum.Total, minimum.Deadlines
	if len(current.Deadlines) > 0 {
		r.CurrentDeadline = current.Deadlines[0].Date
	}
	if minimum.Total > 0 {
		return r, nil
	}
	r.Maximum, r.Boundary = period.Maximum(zero.Days)
	best, _, err := trial(r.Maximum)
	if err != nil {
		return SpendingRoom{}, err
	}
	if err = r.CheckForecast(best.Days); err != nil {
		return SpendingRoom{}, err
	}
	r.WithinBudget = min(max(0, target.Limit-target.Spent), r.Maximum)
	return r, nil
}
