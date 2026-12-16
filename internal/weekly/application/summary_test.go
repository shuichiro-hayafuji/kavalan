package application

import (
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

func TestSummaryDisclosure(t *testing.T) {
	v := View{WeekReview: WeekReview{
		Start: "2032-02-09", End: "2032-02-15", Reflection: "秘密の振り返り",
		Count: 1, Spent: 12, MealDays: 1, Kcal: 160, KnownDays: 1, Weights: 1, Average: 53200,
		Uses: []WeekUse{{Label: "秘密の明細"}}, Budgets: []WeekBudget{{Category: "秘密の費目", WeekSpent: 12, Remaining: 38, Start: "2032-02-13", End: "2032-02-14"}},
		Measurements: []WeekWeight{{Date: "2032-02-13", Grams: 53200}},
		Meals:        []WeekMeal{{Date: "2032-02-13", Known: true, Kcal: 160}},
	}, WeekSummary: dayplan.WeekSummary{Planned: 1, Plans: []dayplan.PlanLine{{Title: "秘密の予定", Date: "2032-02-13", Start: 540, End: 600}}}}
	v.Meals[0].Entries = 1
	for _, detail := range []string{"", "plans", "budget", "meals", "weight"} {
		text, e := v.Summary(detail)
		if e != nil || strings.Contains(text, "秘密") || !strings.HasPrefix(text, v.Start+"〜"+v.End) {
			t.Fatal(text, e)
		}
		for kind, word := range map[string]string{"plans": "予定は1件", "budget": "計12円", "meals": "判明分は計160 kcal", "weight": "平均で53.200 kg"} {
			if strings.Contains(text, word) != (detail == "" || detail == kind) {
				t.Fatal(text, kind)
			}
		}
		for kind, word := range map[string]string{"plans": "実施状況は未確認", "budget": "期間の予算残38円", "meals": "朝昼夜の未入力", "weight": "2032-02-13　53.200 kg"} {
			if strings.Contains(text, word) != (detail == kind) {
				t.Fatal(text, kind)
			}
		}
	}
	if _, e := v.Summary("notes"); e != ErrReview {
		t.Fatal(e)
	}
}

func TestSummaryMissing(t *testing.T) {
	v := View{WeekReview: WeekReview{Start: "2032-02-09", End: "2032-02-15"}}
	text, e := v.Summary("")
	if e != nil || !strings.Contains(text, "対象期間外") || strings.Contains(text, "未実施") || strings.Contains(text, "0 kcal") || strings.Contains(text, "0円") {
		t.Fatal(text, e)
	}
	v.MealDays = 1
	text, e = v.Summary("meals")
	if e != nil || !strings.Contains(text, "カロリーは未確認") || strings.Contains(text, "0 kcal") {
		t.Fatal(text, e)
	}
}

func TestSummaryMissingAndMissed(t *testing.T) {
	v := View{WeekReview: WeekReview{Start: "2032-02-09", End: "2032-02-15", MealDays: 1, Meals: []WeekMeal{{Date: "2032-02-13", Skipped: 1}}}}
	v.Meals[0].Entries = 2
	v.Meals[0].Missing = []string{"夜"}
	v.Planned, v.Missed = 2, 1
	v.Plans = []dayplan.PlanLine{{Date: v.Start, Missed: true}, {Date: v.End}}
	plans, _ := v.Summary("plans")
	meals, _ := v.Summary("meals")
	if strings.Count(plans, "未実施と記録") != 1 || strings.Count(plans, "実施状況は未確認") != 1 {
		t.Fatal(plans)
	}
	if !strings.Contains(meals, "カロリー未確認、欠食1件、朝昼夜の未入力1件") || strings.Contains(meals, "0 kcal") {
		t.Fatal(meals)
	}
}
