package domain

import "testing"

func TestHoldAndRedistribute(t *testing.T) {
	const start, end = "2032-02-14", "2032-04-14"
	b := Budget{ID: "a", Category: "費目", Start: "2032-02-01", End: "2032-03-14", Mode: "unknown", Limit: 18, Spent: 7}
	d, e := b.HoldDifference(start, end, "", "", false)
	if e != nil || d.Hold == nil || d.Hold.Remaining != 11 || d.Hold.Date != start || d.Before != 18 || d.After != 18 {
		t.Fatal(d, e)
	}
	b.Mode = "hold"
	for _, day := range []string{"", "2032-02-13", "2032-02-29", "2032-04-14", "2032-04-15"} {
		d, e = b.HoldDifference(start, end, "dated", day, false)
		if e != nil || d.ValidRedistribution(end) != (day == "2032-02-29" || day == end) {
			t.Fatal(day, e)
		}
	}
	b.Mode = "dated"
	b.Payment = "2032-02-29"
	d, e = b.HoldDifference(start, end, "dated", b.Payment, true)
	if e != nil || d.ValidRedistribution(end) {
		t.Fatal("unchanged")
	}
	d, e = b.HoldDifference(start, end, "daily", "", true)
	if e != nil || !d.ValidRedistribution(end) || d.Hold.PreviousPayment != b.Payment {
		t.Fatal("daily")
	}
	b.Spent = b.Limit
	if _, e = b.HoldDifference(start, end, "daily", "", true); e != ErrChange {
		t.Fatal("spent")
	}
}
