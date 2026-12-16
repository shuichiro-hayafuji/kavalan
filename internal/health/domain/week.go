package domain

import (
	"math"
	"sort"
	"time"
)

type Week struct {
	Start, End string
	Days       []MealDay
}

func SummarizeWeek(at time.Time, meals []Meal, items map[string]Food) Week {
	start := at.AddDate(0, 0, -(int(at.Weekday())+6)%7)
	w := Week{Start: start.Format(time.DateOnly), End: start.AddDate(0, 0, 6).Format(time.DateOnly)}
	for i := range 7 {
		w.Days = append(w.Days, Summary(start.AddDate(0, 0, i).Format(time.DateOnly), meals, items))
	}
	return w
}

type WeekTotals struct {
	Average, Count, MealDays, Recorded, Complete int
	Kcal                                         int64
}

func (w Week) Totals(weights map[string]int) WeekTotals {
	var t WeekTotals
	for _, d := range w.Days {
		if grams := weights[d.Date]; grams > 0 {
			t.Count++
			t.Average += grams
		}
		if d.Entries > 0 {
			t.MealDays++
		}
		if d.Known {
			t.Recorded++
			t.Kcal += d.Kcal
		}
		if !d.Partial {
			t.Complete++
		}
	}
	if t.Count > 0 {
		t.Average = (t.Average + t.Count/2) / t.Count
	}
	return t
}

type Energy struct {
	MealCoverage
	Date           string
	Grams          int
	Kcal           int64
	Known, Partial bool
	Target, Burn   int
}
type Finding struct {
	Label string
	Count int
	Kcal  int64
	Share float64
}
type EnergySummary struct {
	Kcal, ComparedKcal, Burn, Target, VsBurn, VsTarget int64
	Days, Recorded, MealDays                           int
}
type Health struct {
	Summary                            EnergySummary
	Date, Start, End, Effective, Range string
	Revision, Average, Count           int
	Goal                               HealthGoal
	Days                               []Energy
	Pace                               Pace
	Meals, Foods                       []Finding
}

func (week Week) Health(at time.Time, weights map[string]int, goals map[string]HealthGoal, items map[string]Food) Health {
	h := Health{Date: at.Format(time.DateOnly), Start: week.Start, End: week.End}
	h.Effective, h.Goal = EffectiveGoal(goals, h.Date)
	h.Pace = WeightPace(weights, at, h.Goal.Aim)
	totals := week.Totals(weights)
	h.Count, h.Average = totals.Count, totals.Average
	h.Summary.MealDays, h.Summary.Recorded, h.Summary.Kcal = totals.MealDays, totals.Recorded, totals.Kcal
	// 同じ日・区分に分かれている品目を一食にまとめる。
	portions := map[string]map[string]int64{}
	total := int64(0)
	for _, d := range week.Days {
		_, g := EffectiveGoal(goals, d.Date)
		grams := weights[d.Date]
		h.Days = append(h.Days, Energy{d.MealCoverage, d.Date, grams, d.Kcal, d.Known, d.Partial, g.Target, g.Burn})
		if d.Known && !d.Partial && g.Target > 0 {
			h.Summary.Days++
			h.Summary.ComparedKcal += d.Kcal
			h.Summary.Burn += int64(g.Burn)
			h.Summary.Target += int64(g.Target)
			h.Summary.VsBurn += d.Kcal - int64(g.Burn)
			h.Summary.VsTarget += d.Kcal - int64(g.Target)
		}
		for _, m := range d.Meals {
			item := items[m.ItemID]
			if m.Skipped || item.Kcal == nil {
				continue
			}
			key := m.Date + " " + m.Slot
			if portions[key] == nil {
				portions[key] = map[string]int64{}
			}
			v := m.Units * *item.Kcal
			portions[key][item.Name] += v
			total += v
		}
	}
	if h.Goal.Mode == "maintain" && h.Count > 0 {
		h.Range = "範囲内"
		if h.Average < h.Goal.Low {
			h.Range = "下限未満"
		} else if h.Average > h.Goal.High {
			h.Range = "上限超過"
		}
	}
	foods := map[string]Finding{}
	for label, lines := range portions {
		var amount int64
		for name, v := range lines {
			if v <= 0 {
				continue
			}
			amount += v
			f := foods[name]
			f.Label = name
			f.Count++
			f.Kcal += v
			foods[name] = f
		}
		if amount > 0 {
			h.Meals = append(h.Meals, Finding{Label: label, Count: 1, Kcal: amount})
		}
	}
	for _, f := range foods {
		if f.Count >= 2 {
			h.Foods = append(h.Foods, f)
		}
	}
	for _, list := range [][]Finding{h.Meals, h.Foods} {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Kcal == list[j].Kcal {
				return list[i].Label < list[j].Label
			}
			return list[i].Kcal > list[j].Kcal
		})
		for i, f := range list {
			list[i].Share = math.Round(1000*float64(f.Kcal)/float64(total)) / 10
			list[i].Kcal = (f.Kcal + 500) / 1000
		}
	}
	return h
}
