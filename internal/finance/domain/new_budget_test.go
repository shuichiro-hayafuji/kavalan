package domain

import (
	"strings"
	"testing"
)

func TestBudgetWindow(t *testing.T) {
	w := BudgetWindow{Start: "2032-01-19", End: "2032-04-04", Anchor: 15}
	n := int64(3)
	row := NewBudgetRow{Category: "食費", Start: "2032-02-15", Mode: "rate", Yen: &n}
	d, e := w.NewDifference("b", row)
	if e != nil || d.End != "2032-03-14" || d.After != 87 || d.Delta != 87 || d.New == nil {
		t.Fatal(d, e)
	}
	slots, e := w.Slots("食費", w.Start, w.End)
	if e != nil || len(slots) != 3 || slots[0].Start != w.Start || slots[2].End != w.End {
		t.Fatal(slots, e)
	}
	row.Mode = "dated"
	row.Payment = "2032-03-15"
	if _, e = w.NewDifference("b", row); e != ErrChange {
		t.Fatal("outside")
	}
	row.Payment = "2032-02-29"
	if d, e = w.NewDifference("b", row); e != nil || d.After != 3 {
		t.Fatal("leap day")
	}
	w.Budgets = []Budget{{Category: "食費", Start: "2032-03-14", End: "2032-03-15"}}
	if _, e = w.NewDifference("b", row); e != ErrChange {
		t.Fatal("overlap")
	}
	if s, e := w.Slots("食費", w.Start, w.End); e != nil || len(s) != 1 || s[0] != slots[0] {
		t.Fatal(s, e)
	}
	for _, cat := range []string{"", "\t食費", "食\n費", "食\u009f費", strings.Repeat("食", 61)} {
		if _, e = w.Slots(cat, w.Start, w.End); e != ErrChange {
			t.Fatal("category")
		}
	}
}

func TestCommonBudgetPeriods(t *testing.T) {
	w := BudgetWindow{Start: "2032-01-28", End: "2032-04-04", Anchor: 15, Budgets: []Budget{{Category: "食費", Start: "2032-02-01", End: "2032-02-01"}, {Category: "会費", Start: "2032-03-15", End: "2032-03-15"}}}
	n := int64(3)
	rows := []RepeatedBudgetRow{{Category: "食費", Mode: "rate", Yen: &n}, {Category: "会費", Mode: "dated", Yen: &n}}
	slots, e := w.CommonSlots(rows)
	if e != nil || len(slots) != 1 || slots[0] != (BudgetSlot{"2032-02-15", "2032-03-14"}) {
		t.Fatal(slots, e)
	}
	if rows[1].At(slots[0]).Payment != slots[0].Start || rows[0].At(slots[0]).Payment != "" {
		t.Fatal("payment")
	}
	rows[1].Category = "食費"
	if _, e = w.CommonSlots(rows); e != ErrChange {
		t.Fatal("duplicate")
	}
}
