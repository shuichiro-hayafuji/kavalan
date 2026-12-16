package consult

import weekly "github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"

type WeekBudget = weekly.WeekBudget
type WeekUse = weekly.WeekUse
type WeekMeal = weekly.WeekMeal
type WeekWeight = weekly.WeekWeight
type WeekReview = weekly.WeekReview

func (b *Book) Week(date, detail string) (WeekReview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	lots, meals, dates := b.state.mealInputs()
	records := weekly.Records{
		Start: b.state.Start, End: b.state.End,
		Lots: lots, Meals: meals, PurchaseDates: dates,
		Weights: b.daily.weights, Reflections: b.daily.reflections, Revision: b.daily.revision,
		Budgets: b.state.projectionBudgets(), Purchases: b.state.projectionPurchases(),
	}
	out, err := records.Review(date, detail)
	if err != nil {
		return WeekReview{}, ErrCandidate
	}
	return out, nil
}
