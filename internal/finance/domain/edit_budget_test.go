package domain

import "testing"

func TestEditDraft(t *testing.T) {
	n, m := int64(4), int64(6)
	row := NewBudgetRow{Category: "食費", Mode: "rate", Start: "2032-02-15", Yen: &n}
	other := NewBudgetRow{Category: "日用品", Mode: "dated", Start: row.Start, Payment: "2032-02-29", Yen: &n}
	rows := []Difference{{Category: row.Category, Start: row.Start, New: &row}, {Category: other.Category, Start: other.Start, New: &other}}
	edit := BudgetEdit{Category: other.Category, Yen: &m}
	out, index, err := EditDraft(rows, []BudgetEdit{edit}, true)
	if err != nil || len(index) != 1 || index[0] != 1 || *out[0].Yen != 4 || *out[1].Yen != 6 || out[1].Payment != other.Payment {
		t.Fatal(out, index, err)
	}
	*out[1].Yen = 2
	if n != 4 || m != 6 {
		t.Fatal("alias")
	}
	if _, _, e := EditDraft(rows, []BudgetEdit{{Category: row.Category, Yen: &m}}, true); e != ErrChange {
		t.Fatal("food")
	}
	for _, bad := range []Difference{{}, {New: &NewBudgetRow{}}, {New: &row, Category: "別費目", Start: row.Start}} {
		if _, _, e := EditDraft(append(rows, bad), []BudgetEdit{edit}, false); e != ErrChange {
			t.Fatal("incomplete")
		}
	}
}
