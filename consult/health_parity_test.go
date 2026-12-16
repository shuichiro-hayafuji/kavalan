package consult

import (
	"reflect"
	"testing"
)

// 563b266 と同じ操作を写真データなしで確認する。
func TestHealthParity(t *testing.T) {
	b := spendingBook(t)
	const day = "2032-02-13"
	const next = "2032-02-14"
	if _, err := b.SaveDay(DayChange{OperationID: "a", Date: day, Grams: 45000}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SaveDay(DayChange{OperationID: "b", OriginalDate: day, Date: next, Grams: 45500, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	old, e := b.Day(day)
	moved, err := b.Day(next)
	if err != nil || e != nil || old.Grams != 0 || moved.Grams != 45500 || moved.Revision != 2 || len(moved.Photos) != 0 {
		t.Fatal(old, moved, e, err)
	}
	in := lunch("")
	purchase := in.Purchase
	in.Purchase = nil
	in.Food.Lot.PurchaseID = ""
	in.Food.Meals = append(in.Food.Meals, Meal{"half", "bread", next, "昼", 500, false}, Meal{"skip", "", next, "夜", 0, true})
	mealCommit(t, b, in)
	mealCommit(t, b, Intake{Purchase: purchase})
	before := b.Snapshot()
	mealCommit(t, b, Intake{Food: &FoodChange{Link: &FoodLink{LotID: "lot", PurchaseID: "lunch"}}})
	after := b.Snapshot()
	if !reflect.DeepEqual(before.Facts, after.Facts) || !reflect.DeepEqual(before.Purchases, after.Purchases) || !reflect.DeepEqual(before.Budgets, after.Budgets) || after.Food.Lots[0].PurchaseID != "lunch" {
		t.Fatal("purchase changed")
	}
	view, err := after.MealWeek(day)
	if err != nil || view.Kcal != 200 || view.Remaining["bread"] != 0 || !view.Partial || len(view.Days) != 7 {
		t.Fatal(view, err)
	}
	found := false
	for _, d := range view.Days {
		if d.Date == next {
			found = true
			if d.Kcal != 100 || !reflect.DeepEqual(d.Missing, []string{"朝"}) || !reflect.DeepEqual(d.SkippedSlots, []string{"夜"}) {
				t.Fatal(d)
			}
		}
	}
	if !found {
		t.Fatal("missing day")
	}
}
