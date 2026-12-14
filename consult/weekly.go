package consult

import "math"

type WeekBudget struct {
	Category, Start, End string
	WeekSpent, Remaining int64
}
type WeekUse struct {
	Date, Category, Label string
	Amount                int64
}
type WeekMeal struct {
	Date             string
	Kcal             int64
	Known, Partial   bool
	Entries, Skipped int
}
type WeekWeight struct {
	Date  string
	Grams int
}

type WeekReview struct {
	Start, End, Reflection                                               string
	Revision, Count, MealDays, KnownDays, CompleteDays, Weights, Average int
	Spent, Kcal                                                          int64
	Covered                                                              bool
	Budgets                                                              []WeekBudget `json:",omitempty"`
	Uses                                                                 []WeekUse    `json:",omitempty"`
	Meals                                                                []WeekMeal   `json:",omitempty"`
	Measurements                                                         []WeekWeight `json:",omitempty"`
}

// Week は利用日基準で集計する。定期支払やカードの引落額は購入額に足さない。
func (b *Book) Week(date, detail string) (WeekReview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out WeekReview
	if date < "0002-01-01" || date > "9998-12-31" {
		return out, ErrCandidate
	}
	switch detail {
	case "", "plans", "budget", "meals", "weight":
	default:
		return out, ErrCandidate
	}
	week, err := b.state.MealWeek(date)
	if err != nil {
		return out, err
	}
	out.Start, out.End = week.Start, week.End
	out.Reflection = b.daily.reflections[out.Start]
	out.Revision = b.daily.revision
	out.Covered = out.Start >= b.state.Start && out.End <= b.state.End
	for _, d := range week.Days {
		g := b.daily.weights[d.Date]
		if g > 0 {
			out.Weights++
			out.Average += g
		}
		if detail == "weight" {
			out.Measurements = append(out.Measurements, WeekWeight{d.Date, g})
		}
		if len(d.Meals) > 0 {
			out.MealDays++
		}
		if d.Known {
			out.KnownDays++
			out.Kcal += d.Kcal
		}
		if !d.Partial {
			out.CompleteDays++
		}
		if detail == "meals" {
			skips := 0
			for _, m := range d.Meals {
				if m.Skipped {
					skips++
				}
			}
			out.Meals = append(out.Meals, WeekMeal{d.Date, d.Kcal, d.Known, d.Partial, len(d.Meals), skips})
		}
	}
	if out.Weights > 0 {
		out.Average = (out.Average + out.Weights/2) / out.Weights
	}
	indexes := map[string]int{}
	if detail == "budget" {
		for _, v := range b.state.Budgets {
			if v.Start > out.End || v.End < out.Start {
				continue
			}
			indexes[v.ID] = len(out.Budgets)
			out.Budgets = append(out.Budgets, WeekBudget{v.Category, v.Start, v.End, 0, v.Limit - v.Spent})
		}
	}
	for _, p := range b.state.Purchases {
		if p.Use < out.Start || p.Use > out.End {
			continue
		}
		if p.Amount <= 0 || p.Amount > math.MaxInt64-out.Spent {
			return WeekReview{}, ErrCandidate
		}
		out.Spent += p.Amount
		out.Count++
		if detail == "budget" {
			i, ok := indexes[p.BudgetID]
			if !ok {
				return WeekReview{}, ErrCandidate
			}
			v := &out.Budgets[i]
			v.WeekSpent += p.Amount
			out.Uses = append(out.Uses, WeekUse{p.Use, v.Category, p.Label, p.Amount})
		}
	}
	return out, nil
}
