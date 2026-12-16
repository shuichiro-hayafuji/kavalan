// Package application は食事と測定の操作を扱う。
package application

import "github.com/shuichiro-hayafuji/kavalan/internal/health/domain"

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
