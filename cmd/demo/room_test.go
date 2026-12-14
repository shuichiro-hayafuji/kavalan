package main

import "testing"

func TestRoomDialogue(t *testing.T) {
	s := sample()
	for i, q := range []string{"食費を維持して、交際費は副業なしでいくら使える？", "4月15日からの交際費は副業なしでいくら使える？", "4月31日からの交際費は副業なしでいくら使える？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Proposals) != 0 {
			t.Fatal(i, e)
		}
		if i == 2 {
			if len(r.Rooms) != 0 {
				t.Fatal(i)
			}
			continue
		}
		if len(r.Rooms) != 1 || len(r.Sources) != 2 {
			t.Fatal(i)
		}
		x := r.Rooms[0]
		if i == 0 && (!x.Feasible || x.Maximum != 16500 || x.Boundary != "2032-04-14" || x.DebitRisk == nil || x.DebitRisk.Date != "2032-04-15") {
			t.Fatal(x)
		}
		if i == 1 && (x.Feasible || x.MinimumTotal != 5200 || x.Deadlines[0].Date != "2032-04-10") {
			t.Fatal(x)
		}
	}
}
