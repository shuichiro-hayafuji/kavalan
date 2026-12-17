package domain

import "testing"

func TestSalaryPayments(t *testing.T) {
	w := Window{Start: "2032-02-01", End: "2032-02-29"}
	n := int64(7)
	pay := Entry{Fact: Fact{ID: "pay", Category: "給与", Date: w.Start, Yen: &n, Confidence: "estimated"}, Linked: true}
	csv := Entry{Fact: Fact{ID: "csv/a", Category: "振込", Date: w.End, Yen: &n, Confidence: "confirmed"}}
	linked := map[string]string{"pay": "csv/a"}
	rows := []Entry{pay, csv}
	if got := w.SalaryPayments(rows, linked); len(got) != 1 || got[0] != csv.Fact {
		t.Fatal(got)
	}
	for _, date := range []string{"2032-01-31", "2032-03-01"} {
		rows[1].Date = date
		if got := w.SalaryPayments(rows, linked); len(got) != 0 {
			t.Fatal(got)
		}
	}
}
