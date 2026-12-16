package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// f335e15 の各領域の集計、内訳、対象外の日付とエラーを比較する。
func TestWeeklyReviewParity(t *testing.T) {
	h := sha256.New()
	for _, meal := range []string{"empty", "known", "partial"} {
		b := spendingBook(t)
		if meal != "empty" {
			food := lunch("")
			if meal == "partial" {
				food.Food.Meals = append(food.Food.Meals, Meal{"extra", "cake", "2032-02-13", "昼", 500, false})
			}
			mealCommit(t, b, food)
		}
		for i, date := range []string{"2032-02-09", "2032-02-15", "2032-02-16"} {
			if _, e := b.SaveDay(DayChange{Date: date, OperationID: date, Revision: i, Grams: 60000 + i*1000}); e != nil {
				t.Fatal(e)
			}
		}
		for _, date := range []string{"2032-02-08", "2032-02-09", "2032-02-13", "2032-02-15", "2032-02-16", "2032-02-29", "2031-12-31", "invalid", "0001-01-01", "9999-12-31"} {
			for _, detail := range []string{"", "meals", "plans", "weight", "budget", "other"} {
				w, e := b.Week(date, detail)
				raw, err := json.Marshal(w)
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(h, "%s %v\n", raw, e)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "f2074e05a670143d0b2c227d49352b81bbab26d410de8b5e73f6e50a8e184e4b" {
		t.Fatal(got)
	}
}
