package consult

import (
	"math"
	"time"
)

// DailyPreview は対象予算の残り全日に同じ日額を指定する。利用済み額は保持する。
type DailyPreview struct {
	Version, BudgetID string
	Yen               *int64
	OffsetBudgetID    string `json:",omitempty"`
}

type DailyConversion struct {
	BudgetID, Category, Start, End string
	Days, Yen, Spent, Limit        int64
	Offset                         *BudgetOffset `json:",omitempty"`
}

type BudgetOffset struct {
	BudgetID, Category, Payment string
	Reduction, BeforePayment    int64
	DailyOnly                   Coverage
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
		proposal := Proposal{p, result}
		if q.OffsetBudgetID != "" {
			adjusted, offset, e := s.offsetBudget(proposal, b, q.OffsetBudgetID)
			if e != nil {
				return Proposal{}, e
			}
			proposal.Result.Daily.Offset = offset
			adjusted.Result.Daily = proposal.Result.Daily
			return adjusted, nil
		}
		return proposal, nil
	}
	return Proposal{}, ErrChange
}

// 一括払いを減らすと支払日以降の日末残高だけが同額上がる。
// 支払日前に必要な手取りを下限に、必要額を減らせる分だけ調整する。
func (s Snapshot) offsetBudget(p Proposal, daily Budget, id string) (Proposal, *BudgetOffset, error) {
	for _, b := range s.Budgets {
		if b.ID != id {
			continue
		}
		if b.Mode != "dated" || b.Start != daily.Start || b.End != daily.End || b.Payment > s.End || (b.Payment < s.since() && s.ForecastStart == "") {
			return Proposal{}, nil, ErrChange
		}

		o := &BudgetOffset{BudgetID: id, Category: b.Category, Payment: max(b.Payment, s.since()), DailyOnly: p.Result.Impact.Proposed}
		for _, day := range p.Result.Proposed.Forecast.Days {
			if day.Date >= o.Payment {
				break
			}
			o.BeforePayment += day.Additional
		}
		o.Reduction = min(max(0, b.Limit-b.Spent), o.DailyOnly.Total-o.BeforePayment)

		if o.Reduction == 0 {
			return p, o, nil
		}
		limit := b.Limit - o.Reduction
		p.Input.Changes = append(p.Input.Changes, Change{ID: id, Limit: &limit})
		c, err := s.Compare(p.Input.Changes)
		if err != nil {
			return Proposal{}, nil, err
		}

		return Proposal{p.Input, c}, o, nil
	}
	return Proposal{}, nil, ErrChange
}
