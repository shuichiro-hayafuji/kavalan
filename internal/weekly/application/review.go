// Package application は週の振り返りに必要な記録を同じ期間で集計する。
package application

import (
	"errors"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	finance "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
	health "github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

var ErrReview = errors.New("週の集計条件が不正です")

type Records struct {
	Start, End    string
	Budgets       []finance.Budget
	Purchases     []finance.Purchase
	Lots          []health.Lot
	Meals         []health.Meal
	PurchaseDates map[string]string
	Weights       map[string]int
	Reflections   map[string]string
	Revision      int
}

type WeekBudget = finance.WeekBudget
type WeekUse = finance.WeekUse
type WeekMeal struct {
	health.MealCoverage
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

// Review は指定された領域だけ内訳を返す。支出は購入日に一度だけ数える。
func (r Records) Review(date, detail string) (WeekReview, error) {
	var out WeekReview
	if date < "0002-01-01" || date > "9998-12-31" {
		return out, ErrReview
	}
	switch detail {
	case "", "plans", "budget", "meals", "weight":
	default:
		return out, ErrReview
	}
	at, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return out, ErrReview
	}
	items, _, err := health.Stock(r.Lots, r.Meals, r.PurchaseDates)
	if err != nil {
		return out, ErrReview
	}
	week := health.SummarizeWeek(at, r.Meals, items)
	out.Start, out.End = week.Start, week.End
	out.Reflection = r.Reflections[out.Start]
	out.Revision = r.Revision
	out.Covered = out.Start >= r.Start && out.End <= r.End
	totals := week.Totals(r.Weights)
	out.Average, out.Weights = totals.Average, totals.Count
	out.MealDays, out.KnownDays, out.CompleteDays, out.Kcal = totals.MealDays, totals.Recorded, totals.Complete, totals.Kcal
	for _, d := range week.Days {
		g := r.Weights[d.Date]
		if detail == "weight" {
			out.Measurements = append(out.Measurements, WeekWeight{d.Date, g})
		}
		if detail == "meals" {
			out.Meals = append(out.Meals, WeekMeal{d.MealCoverage, d.Date, d.Kcal, d.Known, d.Partial, len(d.SkippedSlots)})
		}
	}
	spending, err := finance.WeeklySpending(out.Start, out.End, r.Budgets, r.Purchases, detail == "budget")
	if err != nil {
		return WeekReview{}, ErrReview
	}
	out.Count, out.Spent = spending.Count, spending.Spent
	out.Budgets, out.Uses = spending.Budgets, spending.Uses
	return out, nil
}

type View struct {
	WeekReview
	dayplan.WeekSummary
}

// WithPlans は予定の集計に家計・健康と同じ期間を使う。
func (w WeekReview) WithPlans(days []dayplan.RecordedDay, detail string) (View, error) {
	summary, err := dayplan.SummarizeWeek(days, w.Start, w.End, detail == "plans")
	if err != nil {
		return View{}, err
	}
	return View{WeekReview: w, WeekSummary: summary}, nil
}
