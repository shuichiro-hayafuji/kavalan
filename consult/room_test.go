package consult

import (
	"reflect"
	"testing"
)

func TestRoomBoundary(t *testing.T) {
	for _, mode := range []string{"daily", "dated"} {
		for cash := int64(0); cash <= 30; cash++ {
			s := fundingFixture()
			s.Opening = cash
			b := &s.Budgets[0]
			b.End = "2032-02-19"
			b.Mode = mode
			b.Payment = "2032-03-01"
			if mode == "daily" {
				b.Payment = ""
			}
			before := clone(s)
			r, e := s.SpendingLimit(RoomRequest{"v", "home"})
			if e != nil || !r.Feasible || !reflect.DeepEqual(before, s) || r.EstimatedIncomes != 1 || r.WithinBudget != min(20, r.Maximum) {
				t.Fatal(cash, r, e)
			}
			if mode == "dated" && (r.Maximum != cash+1 || r.Boundary != "2032-03-15") {
				t.Fatal(r)
			}
			for extra := int64(0); extra <= 1; extra++ {
				c, e := s.Compare([]Change{{b.ID, yen(b.Spent + r.Maximum + extra)}})
				if e != nil {
					t.Fatal(e)
				}
				first := ""
				for _, d := range c.Proposed.Forecast.Days {
					if d.Closing < 0 {
						first = d.Date
						break
					}
				}
				if extra == 0 && first != "" || extra == 1 && (first == "" || first != r.Boundary) {
					t.Fatal(mode, cash, r, extra, first)
				}
			}
		}
	}
}
func TestRoomInfeasibleAndInvalid(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts, Fact{"other", "支払", "2032-02-13", yen(-14), "confirmed"}, Fact{"missing", "未確認", "", nil, "unknown"})
	q := RoomRequest{"v", "home"}
	r, e := s.SpendingLimit(q)
	if e != nil || r.Feasible || r.MinimumTotal != 4 || r.CurrentTotal != 24 || r.UnknownFacts != 1 || len(r.Deadlines) != 1 || r.Deadlines[0].Date != s.Start {
		t.Fatal(r, e)
	}
	if _, e = s.SpendingLimit(RoomRequest{"old", "home"}); e != ErrStale {
		t.Fatal(e)
	}
	if _, e = s.SpendingLimit(RoomRequest{"v", "missing"}); e != ErrChange {
		t.Fatal(e)
	}
	for _, p := range []string{"2032-02-12", "2032-04-01", ""} {
		s.Budgets[0].Payment = p
		if p == "" {
			s.Budgets[0].Mode = "unknown"
		}
		if _, e = s.SpendingLimit(q); e != ErrChange {
			t.Fatal(p, e)
		}
	}
}
