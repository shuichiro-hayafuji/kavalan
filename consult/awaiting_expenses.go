package consult

import (
	"math"
	"sort"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type AwaitingExpense struct {
	Date, Category string
	Card           string `json:",omitempty"`
	Amount         int64
}

type ExpenseComparison struct {
	IncomeComparison
	Items  []AwaitingExpense
	Amount int64
}

// 単発の確認待ち支出に、カードの照合で特定できた未確認の残額だけを加える。
// カードだけの場合は既存の別払い比較を使い、同じ試算を重ねて表示しない。
func (s Snapshot) awaitingExpenses(events []forecast.Event, o Overview) (*ExpenseComparison, error) {
	out, err := s.applyAwaitingExpenses(events, o.CardRisk, nil)
	if err != nil || out == nil {
		return nil, err
	}
	impact, err := s.compareFundingEvents(events, o, len(out.Items))
	if err != nil {
		return nil, err
	}
	out.IncomeComparison = *impact
	return out, nil
}

// カード分は呼び出し側が反映済み。同じ判定を資金繰り、予算相談、本人向け内訳で使う。
func (s Snapshot) applyAwaitingExpenses(events []forecast.Event, cards *CardRisk, applied map[string]bool) (*ExpenseComparison, error) {
	rows := map[string]Fact{}
	for _, f := range s.Facts {
		if !managedID(f.ID) && s.roomUnknown(f) && f.Date != "" && f.Yen != nil && *f.Yen < 0 {
			rows["fact/"+f.ID] = f
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := &ExpenseComparison{}
	if cards != nil {
		out.Amount = cards.Amount
		for _, c := range cards.Charges {
			out.Items = append(out.Items, AwaitingExpense{Date: c.Payment, Category: c.Category, Card: c.Card, Amount: c.Amount})
		}
	}
	for i, e := range events {
		f, ok := rows[e.ID]
		if !ok {
			continue
		}
		if *f.Yen < out.Amount-math.MaxInt64 {
			return nil, ErrLimit
		}
		events[i].Yen = f.Yen
		if applied != nil {
			applied[e.ID] = true
		}
		out.Amount -= *f.Yen
		out.Items = append(out.Items, AwaitingExpense{Date: f.Date, Category: f.Category, Amount: -*f.Yen})
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Date < out.Items[j].Date })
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
	cards, err := s.applyPendingCards(events, plan, scope, applied)
	if err != nil {
		return 0, 0, err
	}
	if all {
		combined, err := s.applyAwaitingExpenses(events, cards, applied)
		if err != nil {
			return 0, 0, err
		}
		if combined != nil {
			return len(combined.Items), combined.Amount, nil
		}
	}
	if cards != nil {
		return len(cards.Charges), cards.Amount, nil
	}
	return 0, 0, nil
}
