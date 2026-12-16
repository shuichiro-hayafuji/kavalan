package domain

import "testing"

func TestAllocateRebased(t *testing.T) {
	w := Window{Start: "2032-02-28", End: "2032-03-01", Rebased: true}
	b := Budget{ID: "d", Category: "food", Start: "2032-02-01", End: w.End, Mode: "daily", Limit: 10, Spent: 2}
	h, u, p := b, b, b
	h.ID, h.Mode = "h", "hold"
	u.ID, u.Mode = "u", "unknown"
	p.ID, p.Mode, p.Payment = "p", "dated", b.Start
	a, err := w.Allocate([]Budget{b, h, u, p}, nil, nil)
	if err != nil || len(a.Events) != 4 || len(a.Holds) != 1 || a.Holds[0].Date != w.Start || a.Holds[0].Yen != 8 || a.Undated["u"] != 8 {
		t.Fatal(a, err)
	}
	for i, date := range []string{w.Start, "2032-02-29", w.End, w.Start} {
		if e := a.Events[i]; e.Date != date || *e.Yen != []int64{-3, -3, -2, -8}[i] {
			t.Fatal(i, e)
		}
	}
	low, ok := int64(1), int64(5)
	c := Change{ID: b.ID, Limit: &ok}
	for _, changes := range [][]Change{{{ID: b.ID, Limit: &low}}, {c, c}, {{ID: "none", Limit: &ok}}, {{ID: b.ID}}} {
		if _, err = w.Allocate([]Budget{b}, changes, nil); err != ErrChange {
			t.Fatal(changes, err)
		}
	}
	if _, err = w.Allocate([]Budget{b, b}, nil, nil); err == nil {
		t.Fatal("duplicate budget")
	}
}
