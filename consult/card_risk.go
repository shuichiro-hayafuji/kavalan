package consult

import (
	"math"
	"sort"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type PendingCharge struct {
	Card, Category, Use, Payment string
	Amount                       int64
}
type CardRisk struct {
	IncomeComparison
	Charges []PendingCharge
	Amount  int64
}

// 複数の請求に載る利用も利用キーごとに一度だけ試算する。
func (s Snapshot) cardRisk(base []forecast.Event, o Overview, pending map[string]Allocation) (*CardRisk, error) {
	if len(pending) == 0 {
		return nil, nil
	}
	risk := &CardRisk{}
	events := append([]forecast.Event(nil), base...)
	for i, e := range events {
		line, ok := pending[e.ID]
		if !ok || e.Yen != nil || e.Date != line.Payment {
			continue
		}
		if line.Remaining < risk.Amount-math.MaxInt64 {
			return nil, ErrSchedule
		}
		amount := line.Remaining
		events[i].Yen = &amount
		risk.Amount -= amount
		risk.Charges = append(risk.Charges, PendingCharge{line.Card, line.Category, line.Use, line.Payment, -amount})
	}
	if len(risk.Charges) == 0 {
		return nil, nil
	}
	sort.SliceStable(risk.Charges, func(i, j int) bool { return risk.Charges[i].Payment < risk.Charges[j].Payment })
	impact, err := s.compareFundingEvents(events, o, len(risk.Charges))
	if err != nil {
		return nil, err
	}
	risk.IncomeComparison = *impact
	return risk, nil
}
