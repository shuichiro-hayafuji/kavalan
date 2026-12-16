package domain

import (
	"errors"
	"slices"
)

var ErrBudgetChanged = errors.New("元の予算が変わりました")

// Prepare は配分を変更し、新規予算の枠を用意する。金額は採用時に ApplyRevisions がまとめて反映する。
func (w BudgetWindow) Prepare(rows []Difference, idFor func(NewBudgetRow) string) ([]Budget, error) {
	w.Budgets = slices.Clone(w.Budgets)
	for i, d := range rows {
		switch {
		case d.Hold != nil:
			if i != 0 {
				return nil, ErrChange
			}
			if err := w.prepareHold(d); err != nil {
				return nil, err
			}
		case d.New != nil:
			if rows[0].Hold != nil || idFor == nil {
				return nil, ErrChange
			}
			expected, e := w.NewDifference(idFor(*d.New), *d.New)
			if e != nil {
				return nil, ErrChange
			}
			// 入力値は検証済み。同じ入力を指すようにして計算結果の全項目を比較する。
			expected.New = d.New
			if expected != d {
				return nil, ErrChange
			}
			for _, b := range w.Budgets {
				if b.ID == d.ID {
					return nil, ErrChange
				}
			}
			mode := d.New.Mode
			if mode == "rate" {
				mode = "daily"
			}
			w.Budgets = append(w.Budgets, Budget{ID: d.ID, Category: d.Category, Start: d.Start, End: d.End, Mode: mode, Payment: d.New.Payment})
		}
	}
	return w.Budgets, nil
}

func (w BudgetWindow) prepareHold(d Difference) error {
	h := d.Hold
	for i, b := range w.Budgets {
		if b.ID != d.ID {
			continue
		}
		expected, e := b.HoldDifference(w.Start, w.End, h.Mode, h.Payment, h.PreviousMode != "")
		if e != nil {
			return ErrBudgetChanged
		}
		if d.After != expected.Before && d.After >= b.Spent && d.After <= 999999999 {
			expected.After = d.After
			expected.Delta = d.After - b.Limit
			expected.Hold.Remaining = d.After - b.Spent
		}
		if *expected.Hold != *h {
			return ErrBudgetChanged
		}
		expected.Hold = h
		if expected != d {
			return ErrBudgetChanged
		}
		mode := h.Mode
		if mode == "" {
			mode = "hold"
		} else if !d.ValidRedistribution(w.End) {
			return ErrChange
		}
		w.Budgets[i].Mode, w.Budgets[i].Payment = mode, h.Payment
		return nil
	}
	return ErrBudgetChanged
}
