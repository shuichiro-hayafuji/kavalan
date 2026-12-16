package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// CardMonth は利用月ではなく、未確認額の引落予定月を指定する。
type CardMonth struct{ Card, Month string }

type PendingCharge = domain.PendingCharge
type CardRisk struct {
	IncomeComparison
	Charges []PendingCharge
	Amount  int64
}

// 複数の請求に載る利用も利用キーごとに一度だけ試算する。
func (s Snapshot) cardRisk(events []forecast.Event, o Overview, plan Schedule) (*CardRisk, error) {
	if len(plan.Lines) == 0 {
		return nil, nil
	}
	trial, err := s.projectionWindow().PendingCards(s.projectionEntries(), events, plan.Lines, nil)
	if err != nil || len(trial.Charges) == 0 {
		return nil, err
	}
	trial.Apply(events, nil)
	risk := &CardRisk{Charges: trial.Charges, Amount: trial.Amount}
	impact, err := s.compareFundingEvents(events, o, len(risk.Charges))
	if err != nil {
		return nil, err
	}
	risk.IncomeComparison = *impact
	return risk, nil
}
