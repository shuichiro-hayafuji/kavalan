package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// BudgetWindow は基準日以降の予測期間と、その期間に影響する既存予算をまとめる。
type BudgetWindow struct {
	Start, End string
	Anchor     int
	Budgets    []Budget
}

// BudgetSlot は基準日以降の、同じ費目の予算が一部も登録されていない期間。
type BudgetSlot struct{ Start, End string }
type NewBudgetRow struct {
	Category, Start, Mode string
	Payment               string `json:",omitempty"`
	Yen                   *int64
}

type Difference struct {
	Hold                     *BudgetHold   `json:",omitempty"`
	New                      *NewBudgetRow `json:",omitempty"`
	ID, Category, Start, End string
	Before, After, Delta     int64
}

type BudgetHold struct {
	PreviousMode    string `json:",omitempty"`
	PreviousPayment string `json:",omitempty"`
	Mode            string `json:",omitempty"`
	Payment         string `json:",omitempty"`
	Date            string
	Remaining       int64
}

// Unicode の制御文字は C0、DEL、C1 に限られる。
func isControl(r rune) bool { return r < 0x20 || 0x7f <= r && r <= 0x9f }

func (s BudgetWindow) Slots(category, from, through string) ([]BudgetSlot, error) {
	if category == "" || strings.TrimSpace(category) != category || utf8.RuneCountInString(category) > 60 || strings.IndexFunc(category, isControl) >= 0 || from < s.Start || through > s.End || s.Anchor < 1 || s.Anchor > 28 {
		return nil, ErrChange
	}
	start, to, e := Dates(s.Start, s.End)
	if e != nil {
		return nil, ErrChange
	}
	var slots []BudgetSlot
	for !start.After(to) {
		next := Clamped(Month(start), s.Anchor)
		if !next.After(start) {
			next = next.AddDate(0, 1, 0)
		}
		a, b := start.Format(time.DateOnly), min(s.End, next.AddDate(0, 0, -1).Format(time.DateOnly))
		start = next
		if a < from || b > through {
			continue
		}
		free := true
		for _, old := range s.Budgets {
			if old.Category == category && old.Start <= b && a <= old.End {
				free = false
				break
			}
		}
		if free {
			slots = append(slots, BudgetSlot{a, b})
		}
	}
	return slots, nil
}

func (s BudgetWindow) NewDifference(id string, row NewBudgetRow) (Difference, error) {
	slots, e := s.Slots(row.Category, s.Start, s.End)
	if e != nil || id == "" || row.Yen == nil || *row.Yen < 0 || *row.Yen > 999999999 {
		return Difference{}, ErrChange
	}
	for _, slot := range slots {
		if slot.Start != row.Start {
			continue
		}
		n := *row.Yen
		switch row.Mode {
		case "daily", "rate", "hold":
			if row.Payment != "" {
				return Difference{}, ErrChange
			}
			if row.Mode == "rate" {
				a, b, _ := Dates(slot.Start, slot.End)
				n *= int64(b.Sub(a)/(24*time.Hour)) + 1
			}
		case "dated":
			if _, e := time.Parse(time.DateOnly, row.Payment); e != nil || row.Payment < slot.Start || row.Payment > slot.End {
				return Difference{}, ErrChange
			}
		default:
			return Difference{}, ErrChange
		}
		return Difference{ID: id, Category: row.Category, Start: slot.Start, End: slot.End, After: n, Delta: n, New: &row}, nil
	}
	return Difference{}, ErrChange
}
