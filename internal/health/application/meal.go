// Package application は食事と測定の操作を扱う。
package application

import (
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

// Link は保存済み購入を参照するだけで支出は作らない。検査が済むまで元の食品を変更しない。
func Link(lots []domain.Lot, meals []domain.Meal, purchases map[string]string, id, previous, next string, unlink bool) (int, error) {
	if id == "" || previous == next || unlink != (next == "") {
		return 0, domain.ErrCandidate
	}
	for i, l := range lots {
		if l.ID != id {
			continue
		}
		if l.PurchaseID != previous {
			return 0, domain.ErrCandidate
		}
		trial := append([]domain.Lot(nil), lots...)
		trial[i].PurchaseID = next
		if _, _, err := domain.Stock(trial, meals, purchases); err != nil {
			return 0, err
		}
		return i, nil
	}
	return 0, domain.ErrCandidate
}

type MealEdit struct {
	Lot    *domain.Lot
	Meals  []domain.Meal
	Remove []string
}

// Apply は食事と購入品の訂正をまとめて仮反映し、在庫と購入との関連を検査する。
func (in MealEdit) Apply(lots []domain.Lot, meals []domain.Meal, purchases map[string]string) ([]domain.Lot, []domain.Meal, error) {
	lots = slices.Clone(lots)
	meals = slices.Clone(meals)
	if len(in.Meals)+len(in.Remove) > 200 {
		return nil, nil, domain.ErrCandidate
	}
	if l := in.Lot; l != nil {
		ix := slices.IndexFunc(lots, func(v domain.Lot) bool { return v.ID == l.ID })
		if ix < 0 {
			lots = append(lots, *l)
		} else {
			old := lots[ix]
			if old.PhotoID != "" && old.PhotoID != l.PhotoID || old.PurchaseID != l.PurchaseID {
				return nil, nil, domain.ErrCandidate
			}
			lots[ix] = *l
		}
	}
	seen := map[string]bool{}
	for _, id := range in.Remove {
		ix := slices.IndexFunc(meals, func(m domain.Meal) bool { return m.ID == id })
		if ix < 0 {
			return nil, nil, domain.ErrCandidate
		}
		meals = slices.Delete(meals, ix, ix+1)
		seen[id] = true
	}
	for _, m := range in.Meals {
		if seen[m.ID] {
			return nil, nil, domain.ErrCandidate
		}
		seen[m.ID] = true
		ix := slices.IndexFunc(meals, func(v domain.Meal) bool { return v.ID == m.ID })
		if ix < 0 {
			meals = append(meals, m)
		} else {
			meals[ix] = m
		}
	}

	if _, _, err := domain.Stock(lots, meals, purchases); err != nil {
		return nil, nil, err
	}
	return lots, meals, nil
}

// CheckReferences は登録済みの写真と同時に確認する購入の対応だけを検査する。
// 既存購入の参照は Stock で日付と重複も照合する。
func CheckReferences(lot domain.Lot, photoExists bool, purchaseID *string, removing bool) error {
	if lot.PhotoID != "" && !photoExists || purchaseID != nil && (removing || *purchaseID != lot.PurchaseID) {
		return domain.ErrCandidate
	}
	return nil
}
