package domain

import (
	"fmt"
	"strings"
)

type MonthlyPart struct {
	Category string
	Amount   int64
}

func NormalizeCategory(v string) string { return strings.ToLower(strings.Join(strings.Fields(v), " ")) }

// 合算額は照合にだけ使い、各サービスの利用から引落を計算する。
func MonthlyRules(parent Series, parts []MonthlyPart) ([]Series, error) {
	if len(parts) == 0 {
		return []Series{parent}, nil
	}
	if len(parts) < 2 || len(parts) > 20 {
		return nil, ErrSchedule
	}
	remaining := -parent.Yen
	seen := map[string]bool{}
	rules := make([]Series, 0, len(parts))
	for i, p := range parts {
		name := NormalizeCategory(p.Category)
		if name == "" || seen[name] || p.Amount <= 0 || p.Amount > remaining {
			return nil, ErrSchedule
		}
		remaining -= p.Amount
		seen[name] = true
		r := parent
		r.ID += fmt.Sprintf("-part-%d", i+1)
		r.Category = strings.TrimSpace(p.Category)
		r.Yen = -p.Amount
		rules = append(rules, r)
	}
	if remaining != 0 {
		return nil, ErrSchedule
	}
	return rules, nil
}
