package application

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type Choice struct {
	ThreadID, Version, OperationID string
	Revision                       uint64
	Number                         int // 本人が選んだ案の番号。先頭を1とする。
}

// Authorize は同じ操作の再送だけを現行版の検査より先に返す。
func (c Choice) Authorize(actor Authority, current string, occupied bool, prior *Choice) (replay bool, err error) {
	if actor != Owner {
		return false, ErrUnauthorized
	}
	if c.OperationID == "" || len(c.OperationID) > 128 || c.ThreadID == "" || c.Version == "" || c.Revision == 0 || c.Number <= 0 {
		return false, domain.ErrChange
	}
	if occupied {
		return false, ErrConflict
	}
	if prior != nil {
		if *prior != c {
			return false, ErrConflict
		}
		return true, nil
	}
	if current != c.Version {
		return false, ErrStale
	}
	return false, nil
}

// CheckAnswer は本人が見ていた回答だけを採用対象にする。
func (c Choice) CheckAnswer(version string, revision uint64, active bool) error {
	if !active || version != c.Version || revision != c.Revision {
		return ErrStale
	}
	return nil
}

// AdoptBudget は指定された予算の差分だけを独立した複製に適用する。試算上の入出金は受け取らない。
func AdoptBudget(w domain.BudgetWindow, diffs []domain.Difference, idFor func(domain.NewBudgetRow) string) ([]domain.Budget, error) {
	if len(diffs) == 0 {
		return nil, domain.ErrChange
	}
	budgets, err := w.Prepare(diffs, idFor)
	if err == domain.ErrBudgetChanged {
		return nil, ErrStale
	}
	if err != nil {
		return nil, err
	}
	revisions := make([]domain.BudgetRevision, len(diffs))
	for i, d := range diffs {
		revisions[i] = domain.BudgetRevision{ID: d.ID, Before: d.Before, After: d.After}
	}
	if !domain.ApplyRevisions(budgets, revisions) {
		return nil, ErrStale
	}
	return budgets, nil
}
