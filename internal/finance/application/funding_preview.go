package application

import (
	"slices"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// FundingInputs は画面と相談で共有する一回分の試算条件。
type FundingInputs struct {
	Window    domain.Window
	Entries   []domain.Entry
	Linked    map[string]string
	Exclude   bool
	Delays    []domain.IncomeDelay
	Available string
	Trial     *int64
	Distinct  bool
	Moves     []domain.Deferral
	Budgets   []domain.Budget
}

type FundingPreview struct {
	BeforeMoves, Events []forecast.Event
	Deferred            domain.DeferralPlan
	Delays              []domain.DelayedIncome
	Excluded            int
	Trial, Held         *int64
}

// Preview は見込み入金を調整し、仮入金の重複を確認した後に支払日を変える。
func (q FundingInputs) Preview(base []forecast.Event) (FundingPreview, error) {
	if q.Exclude && len(q.Delays) > 0 || q.Distinct && q.Trial == nil {
		return FundingPreview{}, domain.ErrChange
	}
	if len(q.Delays)+len(q.Moves) > 100 {
		return FundingPreview{}, ErrLimit
	}
	out := FundingPreview{BeforeMoves: slices.Clone(base)}
	var err error
	if q.Exclude || len(q.Delays) > 0 {
		out.Delays, out.Excluded, err = q.Window.ApplyIncomeTiming(out.BeforeMoves, q.Entries, q.Exclude, q.Delays)
		if err != nil {
			return FundingPreview{}, err
		}
	}
	if q.Trial != nil {
		net := *q.Trial
		if _, e := time.Parse(time.DateOnly, q.Available); e != nil || q.Available < q.Window.Start || q.Available > q.Window.End || net <= 0 || net > 999999999 {
			return FundingPreview{}, domain.ErrChange
		}
		overlap := q.overlapsTrial(out.BeforeMoves, q.Available, net)
		if !overlap && q.Distinct {
			return FundingPreview{}, domain.ErrChange
		}
		if overlap && !q.Distinct {
			out.Held = &net
		} else {
			out.Trial = &net
			out.BeforeMoves = append(out.BeforeMoves, forecast.Event{ID: "trial/net", Date: q.Available, Yen: &net})
		}
	}
	out.Deferred, err = q.Window.DeferBudget(q.Budgets, q.Moves)
	if err != nil {
		return FundingPreview{}, err
	}
	out.Events = append(out.BeforeMoves, out.Deferred.Debits...)
	return out, nil
}

// 試算から除外した見込み入金は重複しない。基準残高に含まれた入金と延期前後の両日を確認する。
func (q FundingInputs) overlapsTrial(events []forecast.Event, date string, net int64) bool {
	counted := map[string]bool{}
	for _, event := range events {
		if event.Yen == nil || *event.Yen != net {
			continue
		}
		if event.Date == date {
			return true
		}
		counted[event.ID] = true
	}
	for _, f := range q.Entries {
		if f.Date == date && f.Yen != nil && *f.Yen == net && (f.Included || counted["fact/"+domain.PaymentID(q.Linked, f.ID)]) {
			return true
		}
	}
	return false
}
