package application

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type ScheduledChange struct {
	ID            string
	Before, After *domain.Fact
}

type ScheduleUpdate struct {
	Unmanaged []domain.Fact
	Scheduled []domain.SourcedFact
	Changes   []ScheduledChange
}

func sameFact(a, b domain.Fact) bool {
	if a.Yen != b.Yen && (a.Yen == nil || b.Yen == nil || *a.Yen != *b.Yen) {
		return false
	}
	a.Yen, b.Yen = nil, nil
	return a == b
}

// ReplaceScheduled は確認用に再生成した予定だけを置換する。
// 残高反映済みの記録は変更も削除もせず、競合時は候補を返さない。
func ReplaceScheduled(current, previous, next []domain.SourcedFact) (ScheduleUpdate, error) {
	old := make(map[string]domain.SourcedFact, len(previous))
	for _, r := range previous {
		old[r.ID] = r
	}
	kept := map[string]bool{}
	matched := map[string]domain.SourcedFact{}
	result := ScheduleUpdate{Unmanaged: make([]domain.Fact, 0, len(current))}
	for _, row := range current {
		original, ok := old[row.ID]
		if !ok {
			kept[row.ID] = true
			result.Unmanaged = append(result.Unmanaged, row.Fact)
			continue
		}
		if !sameFact(original.Fact, row.Fact) || original.Source != row.Source {
			return ScheduleUpdate{}, ErrConflict
		}
		matched[row.ID] = row
	}
	for _, row := range next {
		if kept[row.ID] {
			return ScheduleUpdate{}, ErrConflict
		}
		kept[row.ID] = true
		change := ScheduledChange{ID: row.ID, After: &row.Fact}
		prior, exists := matched[row.ID]
		if exists {
			delete(matched, row.ID)
			change.Before = &prior.Fact
			row.Included = prior.Included
		}
		if !exists || !sameFact(prior.Fact, row.Fact) {
			if prior.Included {
				return ScheduleUpdate{}, ErrConflict
			}
			result.Changes = append(result.Changes, change)
		}
		result.Scheduled = append(result.Scheduled, row)
	}
	for _, row := range previous {
		if prior, ok := matched[row.ID]; ok {
			if prior.Included {
				return ScheduleUpdate{}, ErrConflict
			}
			result.Changes = append(result.Changes, ScheduledChange{ID: row.ID, Before: &prior.Fact})
		}
	}
	return result, nil
}
