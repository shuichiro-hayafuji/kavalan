package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// c84e0cfで記録した120条件の食事・体重・週次振り返りの応答と照合する。
func TestHealthWeekParity(t *testing.T) {
	h := sha256.New()
	const start = "2032-02-09"
	const next = "2032-02-10"
	for _, grams := range []int{0, 59999, 60000, 65000, 65001} {
		for _, goalDay := range []string{"", start, next} {
			for mask := range 8 {
				b := &Book{}
				b.daily.weights = map[string]int{start: grams, next: grams}
				goal := HealthGoal{Mode: "maintain", HeightMM: 1700, Low: 60000, High: 65000, Target: 2000, Burn: 2100}
				if goalDay != "" {
					b.daily.goals = map[string]HealthGoal{goalDay: goal}
				}
				kcal := int64(181)
				b.state.Food.Lots = []Lot{{ID: "lot", Bought: start, Items: []Food{{"a", "A", "個", 3000, &kcal}, {"b", "B", "個", 3000, &kcal}, {"x", "X", "個", 3000, nil}}}}
				if mask&1 != 0 {
					b.state.Food.Meals = []Meal{{"a1", "a", start, "朝", 500, false}, {"a2", "a", start, "朝", 500, false}, {"b1", "b", start, "昼", 1000, false}, {"skip", "", start, "夜", 0, true}}
				}
				if mask&2 != 0 {
					b.state.Food.Meals = append(b.state.Food.Meals, Meal{"a3", "a", next, "朝", 1000, false}, Meal{"b2", "b", next, "昼", 1000, false}, Meal{"b3", "b", next, "夜", 500, false})
				}
				if mask&4 != 0 {
					b.state.Food.Meals = append(b.state.Food.Meals, Meal{"x1", "x", next, "間食", 1000, false})
				}
				summary, e := b.Health(next)
				if e != nil {
					t.Fatal(e)
				}
				meals, e := b.state.MealWeek(next)
				if e != nil {
					t.Fatal(e)
				}
				for _, detail := range []string{"weight", "meals"} {
					review, e := b.Week(next, detail)
					if e != nil || review.Average != summary.Average || review.Kcal != summary.Summary.Kcal || review.MealDays != summary.Summary.MealDays {
						t.Fatal(e, review)
					}
					if e = json.NewEncoder(h).Encode([]any{summary, meals, review}); e != nil {
						t.Fatal(e)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "a618f9612051d0d4eb45977f314aa8030836497e94376d274a220404652b8c2d" {
		t.Fatal(got)
	}
}
