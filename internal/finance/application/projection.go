package application

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func Required(w domain.Window, base []forecast.Event) (forecast.Report, error) {
	return forecast.Project(w.Start, w.End, w.Anchor, w.Opening, base, false)
}

// Project は同じ入出金から複数案を試算できるように入力を変更しない。
func Project(w domain.Window, base []forecast.Event, budgets []domain.Budget, changes []domain.Change, record func(domain.Budget, string, int64)) (forecast.Report, map[string]int64, error) {
	a, err := w.Allocate(budgets, changes, record)
	if err != nil {
		return forecast.Report{}, nil, err
	}
	events := make([]forecast.Event, 0, len(base)+len(a.Events))
	events = append(events, base...)
	events = append(events, a.Events...)
	report, err := forecast.ProjectWithHolds(w.Start, w.End, w.Anchor, w.Opening, events, a.Holds)
	return report, a.Undated, err
}
