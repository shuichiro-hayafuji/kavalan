// Package domain は食事・体重の計算と記録の条件を扱う。
package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
)

var ErrCandidate = errors.New("記録を確認してください")

// Unitsは千分の一単位。Kcalは1単位当たりの概算値で、nilなら未確認。
type Food struct {
	ID, Name, Unit string
	Units          int64
	Kcal           *int64
}
type Lot struct {
	Prices                                 map[string]int64 `json:",omitempty"`
	ID, PhotoID, PurchaseID, Bought, Clock string
	Items                                  []Food
}
type Meal struct {
	ID, ItemID, Date, Slot string
	Units                  int64
	Skipped                bool
}
type MealCoverage struct {
	Entries                             int
	Missing, SkippedSlots, UnknownSlots []string
}

type MealDay struct {
	MealCoverage
	Known   bool
	Date    string
	Kcal    int64
	Partial bool
	Meals   []Meal
}

var slots = []string{"朝", "昼", "夜", "間食"}

func Stock(lots []Lot, meals []Meal, purchases map[string]string) (map[string]Food, map[string]int64, error) {
	items := map[string]Food{}
	remaining := map[string]int64{}
	seen, photos, linked := map[string]bool{}, map[string]bool{}, map[string]bool{}
	bought := map[string]string{}
	for _, l := range lots {
		if l.ID == "" || seen[l.ID] || !ValidDay(l.Bought) || len(l.Items) == 0 || len(l.Items) > 100 {
			return nil, nil, ErrCandidate
		}
		seen[l.ID] = true
		if l.Clock != "" {
			if _, e := time.Parse("15:04", l.Clock); e != nil {
				return nil, nil, ErrCandidate
			}
		}
		if l.PhotoID != "" {
			if photos[l.PhotoID] {
				return nil, nil, ErrCandidate
			}
			photos[l.PhotoID] = true
		}
		if l.PurchaseID != "" {
			if linked[l.PurchaseID] || purchases[l.PurchaseID] != l.Bought {
				return nil, nil, ErrCandidate
			}
			linked[l.PurchaseID] = true
		}
		for key, price := range l.Prices {
			if price < 0 || price > 999999999 || !slices.ContainsFunc(l.Items, func(item Food) bool { return item.ID == key }) {
				return nil, nil, ErrCandidate
			}
		}
		for _, item := range l.Items {
			if item.ID == "" || items[item.ID].ID != "" || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Unit) == "" || item.Units <= 0 || item.Units > 100000000 || item.Kcal != nil && (*item.Kcal < 0 || *item.Kcal > 100000) {
				return nil, nil, ErrCandidate
			}
			items[item.ID] = item
			remaining[item.ID] = item.Units
			bought[item.ID] = l.Bought
		}
	}
	skipped := map[string]bool{}
	ids := map[string]bool{}
	for _, m := range meals {
		key := m.Date + "/" + m.Slot
		if m.ID == "" || ids[m.ID] || !ValidDay(m.Date) || !slices.Contains(slots, m.Slot) {
			return nil, nil, ErrCandidate
		}
		ids[m.ID] = true
		if old, ok := skipped[key]; ok && (old || m.Skipped) {
			return nil, nil, ErrCandidate
		}
		skipped[key] = m.Skipped
		if m.Skipped {
			if m.Units != 0 || m.ItemID != "" {
				return nil, nil, ErrCandidate
			}
			continue
		}
		if m.Units <= 0 || m.Units > remaining[m.ItemID] || m.Date < bought[m.ItemID] {
			return nil, nil, ErrCandidate
		}
		remaining[m.ItemID] -= m.Units
	}
	return items, remaining, nil
}

func Summary(date string, meals []Meal, items map[string]Food) MealDay {
	day := MealDay{Date: date, Meals: []Meal{}}
	present := map[string]bool{}
	var total int64
	for _, m := range meals {
		if m.Date != day.Date {
			continue
		}
		day.Meals = append(day.Meals, m)
		present[m.Slot] = true
		if m.Skipped {
			day.SkippedSlots = append(day.SkippedSlots, m.Slot)
			continue
		}
		if kcal := items[m.ItemID].Kcal; kcal != nil {
			day.Known = true
			total += m.Units * *kcal
		} else {
			day.Partial = true
			if !slices.Contains(day.UnknownSlots, m.Slot) {
				day.UnknownSlots = append(day.UnknownSlots, m.Slot)
			}
		}
	}
	day.Entries = len(day.Meals)
	// 欠食の0 kcalだけで、熱量が分からない食品の摂取量を0としない。
	if day.Entries > 0 && day.Entries == len(day.SkippedSlots) {
		day.Known = true
	}
	for _, slot := range slots[:3] {
		if !present[slot] {
			day.Missing = append(day.Missing, slot)
			day.Partial = true
		}
	}
	day.Kcal = (total + 500) / 1000

	return day
}
