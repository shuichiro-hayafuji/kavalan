package domain

import "errors"

type AllocationIssue struct {
	Category string
	Reason   error
}

var (
	ErrAmbiguousBudget = errors.New("同じ期間に予算が複数あります")
	ErrMissingBudget   = errors.New("対象の予算がありません")
)

// LivingCosts は食費を維持し、残る2費目を本人の指定順に並べる。
func (w Window) LivingCosts(budgets []Budget, start, priority string) ([3]int, *AllocationIssue) {
	second := "交際費"
	if priority == "交際費" {
		second = "日用品"
	} else if priority != "日用品" {
		return [3]int{}, &AllocationIssue{priority, ErrChange}
	}
	indexes := [3]int{-1, -1, -1}
	for j, cat := range []string{"食費", priority, second} {
		for i, b := range budgets {
			if b.Category != cat || b.End < w.Start || b.Start > w.End || (start != "" && b.Start != start) || (start == "" && b.Start > w.Start) {
				continue
			}
			if indexes[j] >= 0 {
				return [3]int{}, &AllocationIssue{cat, ErrAmbiguousBudget}
			}
			indexes[j] = i
		}
		if indexes[j] < 0 {
			return [3]int{}, &AllocationIssue{cat, ErrMissingBudget}
		}
		b, food := budgets[indexes[j]], budgets[indexes[0]]
		if b.Start != food.Start || b.End != food.End || b.End > w.End || !(b.Mode == "daily" || b.Mode == "hold" || b.Mode == "dated" && b.Payment <= w.End && (b.Payment >= w.Start || w.Rebased)) {
			return [3]int{}, &AllocationIssue{cat, ErrChange}
		}
	}
	return indexes, nil
}
