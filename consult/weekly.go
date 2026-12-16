package consult

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type WeekBudget = domain.WeekBudget
type WeekUse = domain.WeekUse
type WeekMeal struct {
	MealCoverage
	Date           string
	Kcal           int64
	Known, Partial bool
	Skipped        int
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
	at, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return out, ErrCandidate
	}
	week, _, _, err := b.state.weekInputs(at)
	if err != nil {
		return out, err
	}
	out.Start, out.End = week.Start, week.End
	out.Reflection = b.daily.reflections[out.Start]
	out.Revision = b.daily.revision
	out.Covered = out.Start >= b.state.Start && out.End <= b.state.End
	totals := week.Totals(b.daily.weights)
	out.Average, out.Weights = totals.Average, totals.Count
	out.MealDays, out.KnownDays, out.CompleteDays, out.Kcal = totals.MealDays, totals.Recorded, totals.Complete, totals.Kcal
	for _, d := range week.Days {
		g := b.daily.weights[d.Date]
		if detail == "weight" {
			out.Measurements = append(out.Measurements, WeekWeight{d.Date, g})
		}
		if detail == "meals" {
			out.Meals = append(out.Meals, WeekMeal{d.MealCoverage, d.Date, d.Kcal, d.Known, d.Partial, len(d.SkippedSlots)})
		}
	}
	spending, err := domain.WeeklySpending(out.Start, out.End, b.state.projectionBudgets(), b.state.projectionPurchases(), detail == "budget")
	if err != nil {
		return WeekReview{}, ErrCandidate
	}
	out.Count, out.Spent = spending.Count, spending.Spent
	out.Budgets, out.Uses = spending.Budgets, spending.Uses
	return out, nil
}
