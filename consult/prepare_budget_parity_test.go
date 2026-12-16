package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// e42f5c1 の新規行と配分変更の組み合わせを固定。入力の破壊も検出する。
func TestPrepareBudgetParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, mode := range []string{"hold", "rate", "daily", "dated"} {
		s := Snapshot{Start: "2032-02-15", End: "2032-04-14", Anchor: 15, Budgets: []Budget{{ID: "b", Start: "2032-02-15", End: "2032-03-14", Category: "登録済み", Limit: 12, Spent: 5, Mode: "hold"}}}
		before := s.Budgets[0]
		n := int64(4)
		r := NewBudgetRow{Category: "新規", Start: s.Start, Yen: &n, Mode: mode}
		if mode == "dated" {
			r.Payment = "2032-02-29"
		}
		a, e := s.newDifference(r)
		if e != nil {
			t.Fatal(e)
		}
		r.Category = "別費目"
		b, e := s.newDifference(r)
		if e != nil {
			t.Fatal(e)
		}
		d, e := s.holdDifference(before, HoldPreview{Mode: "daily"})
		if e != nil {
			t.Fatal(e)
		}
		corrupt := a
		corrupt.After++
		stale := d
		stale.Before++
		below := d
		below.After = 4
		expired := b
		bad := *b.New
		bad.Start = "2032-01-15"
		expired.New = &bad
		limit := Difference{ID: "b", Category: "登録済み", Before: 12, After: 8, Delta: -4}
		for _, first := range []Difference{a, d, stale, corrupt, expired, limit, below} {
			for _, second := range []Difference{a, b, d, limit, below} {
				for _, rows := range [][]Difference{{first}, {first, second}} {
					got, err := s.prepareProposal(rows)
					if e := enc.Encode([]any{got.Budgets, fmt.Sprint(err)}); e != nil {
						t.Fatal(e)
					}
					if len(s.Budgets) != 1 || s.Budgets[0] != before {
						t.Fatal("mutated")
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "7f6d3fdd90f2ebab58b48c795bf0f514dba7341fd7e811c86c666599556f6b9f" {
		t.Fatal(got)
	}
}
