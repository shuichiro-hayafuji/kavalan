package domain

import (
	"testing"
	"time"
)

func TestWeeklyComparison(t *testing.T) {
	const mon = "2032-02-09"
	const tue = "2032-02-10"
	const wed = "2032-02-11"
	at, _ := time.Parse(time.DateOnly, wed)
	kcal := int64(101)
	items := map[string]Food{"a": {Name: "A", Kcal: &kcal}, "b": {Name: "B", Kcal: &kcal}, "x": {Name: "X"}}
	meals := []Meal{
		{"1", "a", mon, "朝", 500, false}, {"2", "a", mon, "朝", 500, false}, {"3", "b", mon, "昼", 1000, false}, {"4", "", mon, "夜", 0, true},
		{"5", "", tue, "朝", 0, true}, {"6", "", tue, "昼", 0, true}, {"7", "", tue, "夜", 0, true},
		{"8", "a", wed, "朝", 1000, false}, {"9", "b", wed, "昼", 1000, false}, {"10", "x", wed, "夜", 1000, false},
	}
	w := SummarizeWeek(at, meals, items)
	goals := map[string]HealthGoal{mon: {Target: 1800, Burn: 2100}, tue: {Target: 2000, Burn: 2200, Mode: "maintain", Low: 60000, High: 65000}}
	h := w.Health(at, map[string]int{mon: 59999, tue: 60000}, goals, items)
	if h.Start != mon || h.End != "2032-02-15" || h.Range != "範囲内" || h.Average != 60000 || h.Count != 2 {
		t.Fatal(h)
	}
	if h.Summary != (EnergySummary{Kcal: 404, ComparedKcal: 202, Burn: 4300, Target: 3800, VsBurn: -4098, VsTarget: -3598, Days: 2, Recorded: 3, MealDays: 3}) {
		t.Fatal(h.Summary)
	}
	if h.Days[1].Partial || !h.Days[1].Known || len(h.Days[1].SkippedSlots) != 3 || !h.Days[2].Partial || h.Days[3].Known {
		t.Fatal(h.Days)
	}
	if len(h.Meals) != 4 || len(h.Foods) != 2 || h.Foods[0] != (Finding{"A", 2, 202, 50}) || h.Foods[1] != (Finding{"B", 2, 202, 50}) {
		t.Fatal(h.Foods)
	}
}
