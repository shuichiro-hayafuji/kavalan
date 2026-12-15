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
func (s Snapshot) cardRisk(base []forecast.Event, o Overview, plan Schedule) (*CardRisk, error) {
	if len(plan.Lines) == 0 {
		return nil, nil
	}
	events := append([]forecast.Event(nil), base...)
	risk, err := s.applyPendingCards(events, plan)
	if err != nil || risk == nil {
		return nil, err
	}
	impact, err := s.compareFundingEvents(events, o, len(risk.Charges))
	if err != nil {
		return nil, err
	}
	risk.IncomeComparison = *impact
	return risk, nil
}

// 呼び出し元の試算専用イベントに、照合できた確認待ちの残額だけを設定する。
func (s Snapshot) applyPendingCards(events []forecast.Event, plan Schedule) (*CardRisk, error) {
	pending := map[string]Allocation{}
	for _, line := range plan.Lines {
		if line.Review && line.Remaining < 0 && line.Payment >= s.since() && line.Payment <= s.End {
			pending["fact/series/"+line.Key] = line
		}
	}
	if len(pending) == 0 {
		return nil, nil
	}
	for _, f := range s.Facts {
		if line, ok := pending["fact/"+f.ID]; ok && (f.Confidence != "unknown" || f.Yen == nil || *f.Yen != line.Remaining || f.Category != line.Category) {
			delete(pending, "fact/"+f.ID)
		}
	}
	risk := &CardRisk{}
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
	return risk, nil
}
