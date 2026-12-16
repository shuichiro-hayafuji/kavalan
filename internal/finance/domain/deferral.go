package domain

import (
	"math"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// Deferral は未消化の生活費から指定額を取り分け、指定日にまとめて引き落とす仮定。
type Deferral struct {
	BudgetID, Payment string
	Amount, Fee       int64
}

type DeferralPlan struct {
	Changes    []Change
	Debits     []forecast.Event
	Categories map[string]string
}

// DeferBudget は未消化額を減らした予算案と、指定日の引き落としを一緒に返す。
func (w Window) DeferBudget(all []Budget, moves []Deferral) (DeferralPlan, error) {
	if len(moves) == 0 {
		return DeferralPlan{}, nil
	}
	categories := make(map[string]string)
	budgets := map[string]Budget{}
	for _, b := range all {
		budgets[b.ID] = b
	}
	var changes []Change
	var debits []forecast.Event
	for _, m := range moves {
		b, ok := budgets[m.BudgetID]
		if !ok || b.End < w.Start || b.Start > w.End || m.Amount <= 0 || m.Amount > b.Limit-b.Spent || m.Fee < 0 || m.Fee > math.MaxInt64-m.Amount {
			return DeferralPlan{}, ErrChange
		}
		categories[m.BudgetID] = b.Category
		delete(budgets, m.BudgetID)
		last := b.End
		if b.Mode == "dated" {
			last = b.Payment
			if w.Rebased {
				last = max(last, w.Start)
			}
		} else if b.Mode != "daily" && b.Mode != "hold" {
			return DeferralPlan{}, ErrChange
		}
		if _, e := time.Parse(time.DateOnly, m.Payment); e != nil || last < w.Start || m.Payment <= last || m.Payment > w.End {
			return DeferralPlan{}, ErrChange
		}
		limit := b.Limit - m.Amount
		changes = append(changes, Change{b.ID, &limit})
		debit := -(m.Amount + m.Fee)
		debits = append(debits, forecast.Event{ID: "hypothesis/" + b.ID, Date: m.Payment, Yen: &debit, Budget: true})
	}
	return DeferralPlan{changes, debits, categories}, nil
}
