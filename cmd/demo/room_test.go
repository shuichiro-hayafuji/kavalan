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

func TestBudgetRoomComparison(t *testing.T) {
	s := sample()
	for _, question := range []string{"食費を守って、見込み入金を除くと、交際費はいくら使える？", "日用品は見込み入金を除くといくらまで使える？"} {
		r, e := s.Discuss(t.Context(), question, simulate)
		if e != nil || len(r.Rooms) != 1 || len(r.Proposals) != 0 {
			t.Fatal(e, r.Text)
		}
		room := r.Rooms[0]
		alt := room.WithoutIncome
		if alt == nil || alt.Feasible || alt.CurrentTotal != 395700 || alt.MinimumTotal != 395700-room.Remaining || alt.Deadlines[0].Date != "2032-04-15" {
			t.Fatal(alt)
		}
	}
}

func TestDailyFoodDialogue(t *testing.T) {
	s := sample()
	for _, q := range []string{"食費は1日いくら使える？", "食費の残りを日割りで教えて", "食費は１日あたりいくら使える？"} {
		r, err := s.Discuss(t.Context(), q, simulate)
		if err != nil || len(r.Rooms) != 1 || len(r.Proposals) != 0 {
			t.Fatal(q, r.Text, err)
		}
		a := r.Rooms[0]
		if len(a.BudgetDaily) != 1 || a.BudgetDaily[0].Yen != 1100 || a.BudgetDaily[0].Days != 31 || a.CurrentTotal != 5200 || len(a.WithinDaily) != 2 || a.WithinDaily[0].Yen != 933 || a.WithinDaily[0].Days != 8 || a.WithinDaily[1].Yen != 932 || a.WithinDaily[1].End != "2032-04-14" || a.WithoutIncome == nil || a.WithoutIncome.Feasible || a.WithoutIncome.WithinDaily != nil {
			t.Fatal(a)
		}
	}
}
