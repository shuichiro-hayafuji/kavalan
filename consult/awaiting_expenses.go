package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type AwaitingExpense = domain.AwaitingExpense

type ExpenseComparison struct {
	IncomeComparison
	Items  []AwaitingExpense
	Amount int64
}

// 単発の確認待ち支出に、カードの照合で特定できた未確認の残額だけを加える。
// カードだけの場合は既存の別払い比較を使い、同じ試算を重ねて表示しない。
func (s Snapshot) awaitingExpenses(events []forecast.Event, o Overview) (*ExpenseComparison, error) {
	var charges []PendingCharge
	if o.CardRisk != nil {
		charges = o.CardRisk.Charges
	}
	trial, err := s.projectionWindow().WithSingleExpenses(s.projectionEntries(), events, charges)
	if err != nil {
		return nil, ErrLimit
	}
	if len(trial.Items) == 0 {
		return nil, nil
	}
	trial.Apply(events, nil)
	out := &ExpenseComparison{Items: trial.Items, Amount: trial.Amount}
	impact, err := s.compareFundingEvents(events, o, len(out.Items))
	if err != nil {
		return nil, err
	}
	out.IncomeComparison = *impact
	return out, nil
}

func (s Snapshot) pendingExpenseTotals(events []forecast.Event, all bool, scope *CardMonth, applied map[string]bool) (int, int64, error) {
	return s.pendingThrough(events, all, scope, applied, s.End)
}

func (s Snapshot) pendingThrough(events []forecast.Event, all bool, scope *CardMonth, applied map[string]bool, end string) (int, int64, error) {
	if all && scope != nil {
		return 0, 0, ErrChange
	}
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return 0, 0, err
	}
	// 請求全体を照合した後、試算に加える支払日だけを絞る。
	s.End = end
	w, entries := s.projectionWindow(), s.projectionEntries()
	cards, err := w.PendingCards(entries, events, plan.Lines, (*domain.CardMonth)(scope))
	if err != nil {
		return 0, 0, err
	}
	if all {
		combined, err := w.WithSingleExpenses(entries, events, cards.Charges)
		if err != nil {
			return 0, 0, ErrLimit
		}
		if len(combined.Items) > 0 {
			cards.Apply(events, applied)
			combined.Apply(events, applied)
			return len(combined.Items), combined.Amount, nil
		}
	}
	cards.Apply(events, applied)
	return len(cards.Charges), cards.Amount, nil
}
