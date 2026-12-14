package consult

import (
	"math"
	"time"
)

// DailyPreview は対象予算の残り全日に同じ日額を指定する。利用済み額は保持する。
type DailyPreview struct {
	Version, BudgetID string
	Yen               *int64
}

type DailyConversion struct {
	BudgetID, Category, Start, End string
	Days, Yen, Spent, Limit        int64
}

func (s Snapshot) dailyPreview(q DailyPreview) (Proposal, error) {
	if q.Version != s.Version {
		return Proposal{}, ErrStale
	}
	if q.Yen == nil || *q.Yen < 0 {
		return Proposal{}, ErrChange
	}
	for _, b := range s.Budgets {
		if b.ID != q.BudgetID {
			continue
		}
		start := max(b.Start, s.since())
		if b.Mode != "daily" || b.End > s.End || b.Spent < 0 {
			return Proposal{}, ErrChange
		}
		from, to, e := dates(start, b.End)
		if e != nil {
			return Proposal{}, ErrChange
		}
		days := int64(to.Sub(from)/(24*time.Hour)) + 1
		if *q.Yen > (math.MaxInt64-b.Spent)/days {
			return Proposal{}, ErrChange
		}
		rate := *q.Yen
		limit := b.Spent + days*rate
		p := Preview{Version: q.Version, Changes: []Change{{ID: b.ID, Limit: &limit}}}
		result, e := s.Compare(p.Changes)
		if e != nil {
			return Proposal{}, e
		}
		result.Daily = &DailyConversion{BudgetID: b.ID, Category: b.Category, Start: start, End: b.End, Days: days, Yen: *q.Yen, Spent: b.Spent, Limit: limit}
		return Proposal{p, result}, nil
	}
	return Proposal{}, ErrChange
}
