package domain

import "testing"

func TestGoalValidation(t *testing.T) {
	loss := HealthGoal{Mode: "loss", HeightMM: 1700, Aim: 65000, Target: 2000, Burn: 2100}
	keep := HealthGoal{Mode: "maintain", HeightMM: 1700, Low: 65000, High: 65000, Target: 2000, Burn: 2100}
	if !loss.Valid() || !keep.Valid() {
		t.Fatal("valid")
	}
	for _, change := range []func(*HealthGoal){
		func(g *HealthGoal) { g.Target = 0 }, func(g *HealthGoal) { g.Burn = 100000 }, func(g *HealthGoal) { g.HeightMM = 3001 },
		func(g *HealthGoal) { g.Mode = "other" }, func(g *HealthGoal) { g.Low = 66000 },
	} {
		for _, g := range []HealthGoal{loss, keep} {
			change(&g)
			if g.Valid() {
				t.Fatal("invalid", g)
			}
		}
	}
}

func TestEstimateBoundaries(t *testing.T) {
	const date = "2032-03-01"
	for _, tc := range []struct {
		mode  string
		grams int
		valid bool
	}{
		{"maintain", 73999, false}, {"maintain", 74000, true}, {"loss", 87999, false}, {"loss", 88000, true}, {"loss", 139999, true}, {"loss", 140000, false},
	} {
		w := map[string]int{"2032-02-24": tc.grams, "2032-02-23": 111000, "2032-03-02": 120000}
		s, e := Estimate(w, date, tc.mode, 2000)
		if tc.valid {
			if e != nil || s.Date != "2032-02-24" || s.Grams != tc.grams || s.Burn <= 0 || (s.Target < s.Burn) != (tc.mode == "loss") {
				t.Fatal(tc, s, e)
			}
		} else if e != ErrCandidate || s != (Suggestion{}) {
			t.Fatal(tc, s, e)
		}
		delete(w, "2032-02-24")
		if _, e = Estimate(w, date, tc.mode, 2000); e != ErrCandidate {
			t.Fatal("old")
		}
	}
}
