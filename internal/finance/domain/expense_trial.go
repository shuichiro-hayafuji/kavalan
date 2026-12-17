package domain

import (
	"errors"
	"math"
	"sort"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type CardMonth struct{ Card, Month string }

type PendingCharge struct {
	Card, Category, Use, Payment string
	Amount                       int64
}

type AwaitingExpense struct {
	Date, Category string
	Card           string `json:",omitempty"`
	Amount         int64
}

var ErrExpenseTotal = errors.New("確認待ち支出の合計が範囲を超えています")

// ExpenseTrial は試算対象の明細だけを保持する。照合と合算が完了してから予測に適用する。
type ExpenseTrial struct {
	Charges []PendingCharge
	Items   []AwaitingExpense
	Amount  int64
	debits  map[string]int64
}

func (t ExpenseTrial) Apply(events []forecast.Event, applied map[string]bool) {
	for i, e := range events {
		if n, ok := t.debits[e.ID]; ok {
			events[i].Yen = &n
			if applied != nil {
				applied[e.ID] = true
			}
		}
	}
}

// PendingCards は利用ごとの未確認残額を支払月で絞る。
func (w Window) PendingCards(entries []Entry, events []forecast.Event, lines []BillAllocation, scope *CardMonth) (ExpenseTrial, error) {
	pending := map[string]BillAllocation{}
	for _, l := range lines {
		if !l.Review || l.Remaining >= 0 || l.Payment < w.Start || l.Payment > w.End {
			continue
		}
		if scope != nil && (l.Card != scope.Card || !strings.HasPrefix(l.Payment, scope.Month+"-")) {
			continue
		}
		pending["series/"+l.Key] = l
	}
	if len(pending) == 0 {
		return ExpenseTrial{}, nil
	}
	valid := map[string]BillAllocation{}
	for _, f := range entries {
		l, ok := pending[f.ID]
		if ok && w.Unknown(f) && f.Yen != nil && *f.Yen == l.Remaining && f.Category == l.Category && f.Date == l.Payment {
			valid["fact/"+f.ID] = l
		}
	}
	t := ExpenseTrial{debits: map[string]int64{}}
	for _, e := range events {
		l, ok := valid[e.ID]
		if !ok || e.Yen != nil || e.Date != l.Payment {
			continue
		}
		if l.Remaining < t.Amount-math.MaxInt64 {
			return ExpenseTrial{}, ErrSchedule
		}
		delete(valid, e.ID)
		t.debits[e.ID] = l.Remaining
		t.Amount -= l.Remaining
		t.Charges = append(t.Charges, PendingCharge{l.Card, l.Category, l.Use, l.Payment, -l.Remaining})
	}
	sort.SliceStable(t.Charges, func(i, j int) bool { return t.Charges[i].Payment < t.Charges[j].Payment })
	return t, nil
}

// WithSingleExpenses はカード分に単発支出を加える。カードしかない場合は重複した比較を作らない。
func (w Window) WithSingleExpenses(entries []Entry, events []forecast.Event, charges []PendingCharge) (ExpenseTrial, error) {
	rows := map[string]Fact{}
	for _, f := range entries {
		if !ManagedID(f.ID) && w.Unknown(f) && f.Date != "" && f.Yen != nil && *f.Yen < 0 {
			rows["fact/"+f.ID] = f.Fact
		}
	}
	if len(rows) == 0 {
		return ExpenseTrial{}, nil
	}
	t := ExpenseTrial{debits: map[string]int64{}}
	for _, c := range charges {
		if c.Amount < 0 || c.Amount > math.MaxInt64-t.Amount {
			return ExpenseTrial{}, ErrExpenseTotal
		}
		t.Amount += c.Amount
		t.Items = append(t.Items, AwaitingExpense{Date: c.Payment, Category: c.Category, Card: c.Card, Amount: c.Amount})
	}
	for _, e := range events {
		f, ok := rows[e.ID]
		if !ok || e.Yen != nil || e.Date != f.Date {
			continue
		}
		if *f.Yen < t.Amount-math.MaxInt64 {
			return ExpenseTrial{}, ErrExpenseTotal
		}
		delete(rows, e.ID)
		t.debits[e.ID] = *f.Yen
		t.Amount -= *f.Yen
		t.Items = append(t.Items, AwaitingExpense{Date: f.Date, Category: f.Category, Amount: -*f.Yen})
	}
	if len(t.debits) == 0 {
		return ExpenseTrial{}, nil
	}
	sort.SliceStable(t.Items, func(i, j int) bool { return t.Items[i].Date < t.Items[j].Date })
	return t, nil
}

// PendingExpenses は合計の検証が済むまで元の入出金に触れない。
// 単発分を含める場合はカードの対象を特定の月に限定しない。
func (w Window) PendingExpenses(entries []Entry, events []forecast.Event, lines []BillAllocation, all bool, scope *CardMonth) (ExpenseTrial, error) {
	if all && scope != nil {
		return ExpenseTrial{}, ErrChange
	}
	cards, err := w.PendingCards(entries, events, lines, scope)
	if err != nil || !all {
		return cards, err
	}
	combined, err := w.WithSingleExpenses(entries, events, cards.Charges)
	if err != nil {
		return ExpenseTrial{}, err
	}
	if len(combined.Items) == 0 {
		return cards, nil
	}
	for id, n := range cards.debits {
		combined.debits[id] = n
	}
	combined.Charges = cards.Charges
	return combined, nil
}

// Count は実際に試算へ反映する出金の件数。
func (t ExpenseTrial) Count() int { return len(t.debits) }
