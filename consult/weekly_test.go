package consult

import "testing"

func TestWeekScope(t *testing.T) {
	b := spendingBook(t)
	food := lunch("")
	food.Food.Meals = append(food.Food.Meals, Meal{"skipped", "", "2032-02-13", "朝", 0, true})
	mealCommit(t, b, food)
	for i, date := range []string{"2032-02-09", "2032-02-15", "2032-02-16"} {
		if _, e := b.SaveDay(DayChange{Date: date, OperationID: date, Revision: i, Grams: 60000 + i*1000}); e != nil {
			t.Fatal(e)
		}
	}
	w, e := b.Week("2032-02-15", "")
	if e != nil || w.Start != "2032-02-09" || w.End != "2032-02-15" || w.Covered || w.Weights != 2 || w.Average != 60500 || w.Count != 1 || w.Spent <= 0 || w.MealDays != 1 || w.CompleteDays != 0 || w.Budgets != nil || w.Meals != nil || w.Uses != nil || w.Measurements != nil {
		t.Fatal(w, e)
	}
	for _, detail := range []string{"weight", "budget", "meals"} {
		d, e := b.Week(w.Start, detail)
		if e != nil || (len(d.Measurements) == 7) != (detail == "weight") || (len(d.Budgets) == 3) != (detail == "budget") || (len(d.Meals) == 7) != (detail == "meals") {
			t.Fatal(detail, d, e)
		}
		if detail == "meals" && (d.Meals[4].Skipped != 1 || d.Meals[1].Entries != 0) {
			t.Fatal(d)
		}
		if detail == "budget" && (d.Budgets[0].WeekSpent != w.Spent || d.Budgets[0].Remaining != 30-w.Spent || len(d.Uses) != 1) {
			t.Fatal(d)
		}
	}
	later, e := b.Week("2032-02-16", "budget")
	if e != nil || later.Spent != 0 || later.Weights != 1 || later.Average != 62000 {
		t.Fatal(later, e)
	}
}
func TestWeeklyNoteReplay(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	note := "来週は余裕を持ちたい"
	change := DayChange{OperationID: "note", Date: "2032-02-09", Reflection: &note}
	for i := 0; i < 2; i++ {
		if rev, e := b.SaveDay(change); e != nil || rev != 1 {
			t.Fatal(rev, e)
		}
	}
	r := openTest(t, privateDir(t), z)
	w, e := r.Week("2032-02-15", "")
	if e != nil || w.Reflection != note || w.Revision != 1 || w.Weights != 0 {
		t.Fatal(w, e)
	}
	change.OperationID = "new"
	if _, e = r.SaveDay(change); e != ErrStale {
		t.Fatal(e)
	}
	change.Revision = 1
	change.Grams = 62000
	if _, e = r.SaveDay(change); e != ErrCandidate {
		t.Fatal(e)
	}
	change.Grams = 0
	note = ""
	if _, e = r.SaveDay(change); e != nil {
		t.Fatal(e)
	}
	w, e = r.Week("2032-02-15", "")
	if e != nil || w.Reflection != "" || w.Revision != 2 {
		t.Fatal(w, e)
	}
}
