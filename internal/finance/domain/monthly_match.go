package domain

import "strings"

type BundleLink struct{ Part, Rule, Label string }

// MonthlyMatch は登録済みの支出のうち、本人に重複の判断を求める候補を絞る。
type MonthlyMatch struct {
	category, source, key string
	amount                int64
	linked, reused        map[string]bool
}

func NewMonthlyMatch(name, source, key string, amount int64, linked map[string]bool, links []BundleLink) MonthlyMatch {
	m := MonthlyMatch{category: NormalizeCategory(name), source: source, key: "monthly-" + key, amount: amount, linked: linked, reused: map[string]bool{}}
	for _, l := range links {
		if m.sameBundle(l.Part) {
			m.reused[l.Rule] = true
		}
	}
	return m
}

func (m MonthlyMatch) sameBundle(id string) bool {
	base, _, _ := strings.Cut(id, "-part-")
	return m.linked[base] || base == m.key
}

func (m MonthlyMatch) MatchesRule(r Series, since string) bool {
	if r.Yen >= 0 || r.Last != "" && r.Last < since {
		return false
	}
	return m.reused[r.ID] || m.sameBundle(r.ID) || NormalizeCategory(r.Category) == m.category || (-r.Yen == m.amount && r.Card == m.source)
}

func (m MonthlyMatch) MatchesEntry(f Entry, since string) bool {
	return !ManagedID(f.ID) && f.Date >= since && f.Yen != nil && *f.Yen < 0 && !f.Included && NormalizeCategory(f.Category) == m.category
}
