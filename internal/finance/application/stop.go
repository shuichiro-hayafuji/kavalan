package application

import (
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type StopBalance struct {
	Closing, Funding int64
	FirstGap         *domain.Deadline `json:",omitempty"`
	DebitRisk        bool
}

type StopIncome struct {
	Count         int
	Before, After *StopBalance
	FirstIncrease *domain.FundingIncrease `json:",omitempty"`
}

type StopComparison struct {
	Before, After *StopBalance
	WithoutIncome *StopIncome
}

// CompareStop は同じ予算と収入条件で継続・終了を比べる。見込み入金の除外は試算用のコピーに限る。
func CompareStop(w domain.Window, base []forecast.Event, budgets []domain.Budget, omit map[string]bool, estimates []domain.Fact) (StopComparison, error) {
	calculate := func(events []forecast.Event) (*StopBalance, domain.FundingPlan, error) {
		report, _, err := Project(w, events, budgets, nil, nil)
		if err != nil {
			return nil, domain.FundingPlan{}, err
		}
		p := domain.Summarize(report, "")
		b := &StopBalance{Closing: report.Days[len(report.Days)-1].Closing, Funding: p.Total, DebitRisk: len(p.DebitRisks) > 0}
		if len(p.Deadlines) > 0 {
			b.FirstGap = &p.Deadlines[0]
		}
		return b, p, nil
	}
	before, _, err := calculate(base)
	if err != nil {
		return StopComparison{}, err
	}
	kept := make([]forecast.Event, 0, len(base))
	for _, e := range base {
		if !omit[e.ID] {
			kept = append(kept, e)
		}
	}
	after, plan, err := calculate(kept)
	if err != nil {
		return StopComparison{}, err
	}
	out := StopComparison{Before: before, After: after}
	if len(estimates) == 0 {
		return out, nil
	}
	trial := slices.Clone(base)
	count := domain.OmitEstimatedIncome(trial, estimates)
	if count == 0 {
		return out, nil
	}
	domain.OmitEstimatedIncome(kept, estimates)
	current, _, err := calculate(trial)
	if err != nil {
		return StopComparison{}, err
	}
	stopped, without, err := calculate(kept)
	if err != nil {
		return StopComparison{}, err
	}
	out.WithoutIncome = &StopIncome{Count: count, Before: current, After: stopped, FirstIncrease: domain.FirstFundingIncrease(plan, without)}
	return out, nil
}
