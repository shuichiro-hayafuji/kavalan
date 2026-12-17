package domain

import "testing"

func TestInvoiceComparisonBoundaries(t *testing.T) {
	w := Window{Start: "2031-12-15", End: "2032-01-20"}
	bills := []Bill{{Card: "c", Payment: w.Start, Amount: 3, Confirmed: true}, {Card: "c", Payment: w.End, Amount: 8}}
	previous := map[string]BillRevision{bills[1].Key(): {Payment: "2032-01-19", Amount: 10, AllocationChanged: true}}
	compare := func(monthly bool) InvoiceComparison {
		t.Helper()
		rows, e := w.CompareInvoices(bills, previous, "c", w.Start, w.End, monthly)
		if e != nil || len(rows) == 0 {
			t.Fatal(rows, e)
		}
		return rows[len(rows)-1]
	}
	a, b := compare(true), compare(false)
	if a.Delta == nil || *a.Delta != 5 || !a.Reference.Confirmed || a.Current.Confirmed || a.AllocationChanged || b.Delta == nil || *b.Delta != -2 || !b.AllocationChanged {
		t.Fatal(a, b)
	}
	for _, bad := range []Bill{bills[1], {Card: "c", Payment: "2031-12-32"}, {Card: "c", Payment: w.End, Amount: -1}} {
		if _, e := w.CompareInvoices(append(bills, bad), previous, "c", w.Start, w.End, false); e != ErrSchedule {
			t.Fatal(bad, e)
		}
	}
	for _, bad := range []BillRevision{{Payment: w.Start}, {Payment: "2032-01-17", Amount: -1}} {
		previous[bills[1].Key()] = bad
		if _, e := w.CompareInvoices(bills, previous, "c", w.Start, w.End, false); e != ErrSchedule {
			t.Fatal(bad, e)
		}
	}
	if _, e := w.CompareInvoices(bills, nil, "c", w.Start, "2032-01-21", true); e != ErrInvoiceRange {
		t.Fatal(e)
	}
}
