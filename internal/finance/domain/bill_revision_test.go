package domain

import "testing"

func TestCompareBills(t *testing.T) {
	original := Bill{Card: "A", Payment: "2032-02-18", Amount: 25}
	shifted := original
	shifted.Payment = "2032-02-19"
	raised := original
	raised.Amount = 30
	final := original
	final.Confirmed = true
	split := original
	split.Included = map[string]int64{"rule/2032-01": 1}
	first := Bill{Card: "B", Payment: "2032-02-18", Amount: 4}
	for _, after := range []Bill{original, shifted, raised, final, split, first} {
		for _, postponing := range []bool{false, true} {
			changes := CompareBills([]Bill{original}, []Bill{after}, postponing)
			if after.Payment == original.Payment && after.Amount == original.Amount && !after.Confirmed && after.Included == nil {
				if len(changes) != 0 {
					t.Fatal("no change")
				}
				continue
			}
			if len(changes) != 1 {
				t.Fatal(changes)
			}
			c := changes[0]
			if after.Card == "B" {
				if !c.Revision.First || c.Before != nil || c.Delta != 4 || c.ReleaseFee {
					t.Fatal(c)
				}
				continue
			}
			if c.Revision.Payment != original.Payment || c.Revision.Amount != original.Amount || c.Revision.First || c.Revision.AllocationChanged != (after.Included != nil) || c.Before == nil || c.Delta != after.Amount-25 {
				t.Fatal(c)
			}
			if c.ReleaseFee != (!postponing && after.Payment == original.Payment) {
				t.Fatal("fee", c)
			}
		}
	}
}
