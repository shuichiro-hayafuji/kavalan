package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/application"

type PayCorrection = application.PayCorrection

func (s Snapshot) payCorrections(intent FactIntent) ([]PayCorrection, error) {
	if !intent.NewNetIncome() || intent.Date < s.since() || intent.Date > s.End || len(s.Schedule.Rules) == 0 {
		return nil, nil
	}
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return nil, err
	}
	return intent.PayCorrections(s.projectionEntries(), plan.Lines)
}
