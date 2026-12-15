package consult

import "encoding/json"

// PeriodPreview は日割り予算の残額または総額を指定して試算する。採用は別操作。
type PeriodPreview struct {
	Version, BudgetID, Unit string
	Yen                     *int64
	OffsetBudgetID          string `json:",omitempty"`
}

func (s Snapshot) periodPreview(q PeriodPreview, turn Turn, base Reply) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if q.Yen == nil || *q.Yen < 0 || *q.Yen > 9999999 || q.BudgetID == "" || q.BudgetID == q.OffsetBudgetID {
		return Reply{}, ErrChange
	}
	u := budgetUnit{id: q.BudgetID, offset: q.OffsetBudgetID}
	switch q.Unit {
	case "remaining":
		u.kind = remainingLimit
	case "total":
		u.kind = periodLimit
	default:
		return Reply{}, ErrChange
	}
	// このターンで方針と一緒に一意に取得できた予算だけを使う。
	seen := map[string]Budget{}
	for _, x := range turn.History {
		var req struct{ Query *Query }
		var sel Selection
		if json.Unmarshal([]byte(x.Request), &req) != nil || req.Query == nil || req.Query.Kind != "policies" || json.Unmarshal([]byte(x.Result), &sel) != nil || len(sel.Budgets) != 1 {
			return Reply{}, ErrStep
		}
		b := sel.Budgets[0]
		if (b.ID != u.id && b.ID != u.offset) || max(s.since(), b.Start) != sel.Start || b.End > s.End {
			return Reply{}, ErrStep
		}
		seen[b.ID] = b
	}
	b, ok := seen[u.id]
	if !ok || b.Mode != "daily" {
		return Reply{}, ErrStep
	}
	if u.offset != "" {
		other, found := seen[u.offset]
		if !found || other.Mode != "dated" || other.Start != b.Start || other.End != b.End || other.Payment > s.End {
			return Reply{}, ErrStep
		}
	}
	r, unit, e := s.calculateUnit(u, *q.Yen, "日割り予算の試算")
	if e != nil {
		return Reply{}, e
	}
	r.Sources = append(base.Sources, r.Sources...)
	r.PreviousCount = base.PreviousCount
	r.periodUnit = unit
	r.LocalPreview = false
	return r, nil
}
