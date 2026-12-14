package dayplan

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestAssess(t *testing.T) {
	p, _ := day().Propose(nil, nil)
	var costs []Cost
	for _, v := range p.Decisions {
		n := int64(100)
		costs = append(costs, Cost{v.ID, "fixture", &n})
	}
	for _, tc := range []struct {
		balance    int64
		deferCount int
		fixed      bool
	}{
		{400, 0, false}, {399, 1, false}, {200, 2, false}, {100, 3, false}, {99, 3, true}, {-1, 3, true},
	} {
		b := map[string]int64{"fixture": tc.balance}
		r, e := Assess(p.Decisions, costs, b, false)
		if e != nil || len(r) != 1 || r[0].Amounts != nil || r[0].Exceeds != (tc.balance < 400) || r[0].AlreadyOver != (tc.balance < 0) || len(r[0].Defer) != tc.deferCount || r[0].FixedShortfall != tc.fixed {
			t.Fatal(tc, r, e)
		}
		if tc.deferCount > 0 && r[0].Defer[0] != "a" {
			t.Fatal("low first")
		}
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "Amounts") {
			t.Fatal("amount leak")
		}
		r, e = Assess(p.Decisions, costs, b, true)
		if e != nil || *r[0].Amounts != (Amounts{tc.balance, 400, 400 - tc.balance}) {
			t.Fatal(r, e)
		}
	}
	costs[0].Category = "other"
	r, e := Assess(p.Decisions, costs, map[string]int64{"fixture": 300, "other": 0}, true)
	if e != nil || !r[0].Exceeds || r[1].Exceeds || r[0].Amounts.Estimate != 100 {
		t.Fatal(r, e)
	}
	if p.Decisions[0].ID != "c" || p.Decisions[1].ID != "b" {
		t.Fatal("order changed")
	}
}
func TestIncompleteCosts(t *testing.T) {
	p, _ := day().Propose(nil, nil)
	v := p.Decisions[:1]
	n, zero := int64(-1), int64(0)
	for _, costs := range [][]Cost{nil, {{"c", "a", nil}}, {{"c", "a", &n}}, {{"c", "b", &zero}}, {{"x", "", &zero}}, {{"c", "a", &zero}}} {
		if _, err := Assess(v, costs, map[string]int64{"a": math.MinInt64}, true); err == nil {
			t.Fatal(costs)
		}
	}
	if r, e := Assess(v, []Cost{{"c", "", &zero}}, nil, true); e != nil || len(r) != 0 {
		t.Fatal(r, e)
	}
}
