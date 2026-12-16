package dayplan

import (
	"math"
	"sort"
)

type Cost struct {
	ID, Category string
	Yen          *int64
}
type Amounts struct{ Remaining, Estimate, Over int64 }
type Assessment struct {
	Category       string
	Exceeds        bool
	AlreadyOver    bool
	Defer          []string `json:",omitempty"`
	FixedShortfall bool
	Amounts        *Amounts `json:",omitempty"`
}

// Assess は採用した活動の見込みを費目別に合算し、固定予定を守れる範囲で代替案を返す。
func Assess(events []Decision, costs []Cost, balances map[string]int64, details bool) ([]Assessment, error) {
	if len(events) == 0 || len(events) != len(costs) {
		return nil, ErrPlan
	}
	byID := map[string]Cost{}
	for _, v := range costs {
		if _, dup := byID[v.ID]; dup || v.Yen == nil || *v.Yen < 0 || *v.Yen > 999999999 {
			return nil, ErrPlan
		}
		byID[v.ID] = v
	}
	grouped := map[string][]Decision{}
	var categories []string
	for _, v := range events {
		c, ok := byID[v.ID]
		if !ok || v.When == nil {
			return nil, ErrPlan
		}
		if c.Category == "" && *c.Yen == 0 {
			continue
		}
		if _, ok := balances[c.Category]; !ok {
			return nil, ErrPlan
		}
		if grouped[c.Category] == nil {
			categories = append(categories, c.Category)
		}
		grouped[c.Category] = append(grouped[c.Category], v)
	}
	out := []Assessment{}
	for _, cat := range categories {
		group := grouped[cat]
		remaining := balances[cat]
		var total int64
		for _, v := range group {
			n := *byID[v.ID].Yen
			if n > math.MaxInt64-total {
				return nil, ErrPlan
			}
			total += n
		}
		if remaining < total-math.MaxInt64 {
			return nil, ErrPlan
		}
		r := Assessment{Category: cat, Exceeds: total > remaining, AlreadyOver: remaining < 0}
		if details {
			r.Amounts = &Amounts{remaining, total, max(total-remaining, 0)}
		}
		if r.Exceeds {
			// 低、中の順。同じ優先度では少ない変更で済むよう費用の大きな活動から外す。
			sort.SliceStable(group, func(i, j int) bool {
				a, b := group[i], group[j]
				if a.Priority != b.Priority {
					return a.Priority == Low || b.Priority == High
				}
				return *byID[a.ID].Yen > *byID[b.ID].Yen
			})
			left := total
			for _, v := range group {
				n := *byID[v.ID].Yen
				if left <= max(remaining, 0) || v.Priority == High || n == 0 {
					continue
				}
				left -= n
				r.Defer = append(r.Defer, v.ID)
			}
			r.FixedShortfall = left > max(remaining, 0)
		}
		out = append(out, r)
	}
	return out, nil
}
