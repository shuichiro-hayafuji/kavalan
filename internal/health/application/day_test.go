package application

import (
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
)

func TestDayEdit(t *testing.T) {
	d := DayEdit{Measurement: domain.Measurement{Date: "2032-02-16"}}
	if !d.ValidRequest("id", 6<<20) || d.ValidRequest(" ", 1) || d.ValidRequest("id", 6<<20+1) || d.Check(nil, false, false) == nil {
		t.Fatal("入力と未測定")
	}
	reflection := strings.Repeat("あ", 1000)
	d.Reflection = &reflection
	if err := d.Check(nil, false, false); err != nil {
		t.Fatal(err)
	}
	reflection += "い"
	if d.Check(nil, false, false) == nil {
		t.Fatal("振り返りの上限")
	}
	d.Photo = true
	if d.CheckPhoto(false) == nil {
		t.Fatal("写真と振り返りの混在")
	}
	d.Reflection = nil
	if d.Check(nil, false, false) == nil || d.Check(nil, true, true) != domain.ErrOccupied || d.Check(nil, true, false) != nil {
		t.Fatal("写真検証")
	}
	if CheckRevision(2, 1, true, false, true) != Repeated || CheckRevision(2, 1, true, true, true) != Conflict || CheckRevision(2, 1, false, false, false) != Stale {
		t.Fatal("再送・競合")
	}
}

func TestRejectedMealEditKeepsStock(t *testing.T) {
	lot := domain.Lot{ID: "box", PhotoID: "pic", Bought: "2032-02-16", Items: []domain.Food{{ID: "item", Name: "食品", Unit: "個", Units: 1000}}}
	lots := []domain.Lot{lot}
	meal := domain.Meal{ID: "a", ItemID: "item", Date: lot.Bought, Slot: "昼", Units: 500}
	meals := []domain.Meal{meal}
	if _, _, err := (MealEdit{}).Apply(lots, meals, nil); err != nil {
		t.Fatal(err)
	}
	meal.Units = 1001
	if _, _, err := (MealEdit{Meals: []domain.Meal{meal}}).Apply(lots, meals, nil); err == nil || meals[0].Units != 500 {
		t.Fatal("在庫超過")
	}
	lot.PhotoID = "new"
	if _, _, err := (MealEdit{Lot: &lot}).Apply(lots, meals, nil); err == nil || lots[0].PhotoID != "pic" {
		t.Fatal("写真の上書き")
	}
}
