package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func omitEstimatedIncome(base []forecast.Event, estimates []Fact) int {
	rows := make([]domain.Fact, len(estimates))
	for i, f := range estimates {
		rows[i] = domain.Fact(f)
	}
	return domain.OmitEstimatedIncome(base, rows)
}

type IncomeComparison struct {
	Count             int
	Required, Planned IncomeImpact
}

type IncomeImpact = domain.IncomeImpact
type IncomeDifference = domain.IncomeDifference

func (s Snapshot) withoutIncome(base []forecast.Event, o Overview) (*IncomeComparison, error) {
	count := omitEstimatedIncome(base, o.EstimatedIncome)
	return s.compareFundingEvents(base, o, count)
}

func (s Snapshot) compareFundingEvents(base []forecast.Event, o Overview, count int) (*IncomeComparison, error) {
	required, err := s.required(base)
	if err != nil {
		return nil, err
	}
	planned, err := s.scenario(base, nil, nil)
	if err != nil {
		return nil, err
	}
	r, err := domain.CompareIncome(o.Required, required, o.RequiredFunding)
	if err != nil {
		return nil, err
	}
	p, err := domain.CompareIncome(o.Planned, planned.Forecast, o.PlannedFunding)
	if err != nil {
		return nil, err
	}
	return &IncomeComparison{Count: count, Required: r, Planned: p}, nil
}
