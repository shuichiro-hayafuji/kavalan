package consult

import (
	"reflect"
	"testing"
)

func TestCardRelief(t *testing.T) {
	s := fundingFixture()
	q := FundingRequest{Version: "v", Moves: []Deferral{{"home", "2032-02-16", 12, 2}}}
	r, err := s.Funding(q)
	want := []ReliefWindow{{"2032-02-13", "2032-03-15", 10, 10, "2032-02-13"}}
	if err != nil || !reflect.DeepEqual(r.CardRelief, want) {
		t.Fatal(r.CardRelief, err)
	}
	q.ExcludeEstimatedIncome = true
	r, err = s.Funding(q)
	want[0].Ends = "2032-02-16"
	if err != nil || !reflect.DeepEqual(r.CardRelief, want) {
		t.Fatal(r.CardRelief, err)
	}
	q.AvailableFrom, q.TrialNet = "2032-02-13", yen(7)
	r, err = s.Funding(q)
	want[0].Initial, want[0].Peak = 3, 3
	if err != nil || !reflect.DeepEqual(r.CardRelief, want) || r.Current.Total != 10 {
		t.Fatal(r, err)
	}
	q.TrialNet = yen(30)
	r, err = s.Funding(q)
	if err != nil || len(r.CardRelief) != 0 {
		t.Fatal(r, err)
	}
	q.Moves = nil
	r, err = s.Funding(q)
	if err != nil || len(r.CardRelief) != 0 {
		t.Fatal(r, err)
	}
}

func TestSeparateReliefWindows(t *testing.T) {
	a := FundingPlan{Deadlines: []Deadline{{Date: "01", Additional: 3, Cumulative: 3}, {Date: "02", Additional: 2, Cumulative: 5}, {Date: "03", Additional: 2, Cumulative: 7}, {Date: "05", Additional: 5, Cumulative: 12}, {Date: "06", Additional: 2, Cumulative: 14}}}
	b := FundingPlan{Deadlines: []Deadline{{Date: "02", Additional: 2, Cumulative: 2}, {Date: "04", Additional: 6, Cumulative: 8}, {Date: "06", Additional: 2, Cumulative: 10}}}
	want := []ReliefWindow{{"01", "04", 3, 5, "03"}, {"05", "", 4, 4, "05"}}
	if got := reliefWindows(a, b); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestDelayedPayChangesReliefEnd(t *testing.T) {
	s := fundingFixture()
	q := FundingRequest{
		Version: "v",
		Delays:  []IncomeDelay{{FactID: "pay", Date: "2032-02-17"}},
		Moves:   []Deferral{{"home", "2032-02-16", 12, 0}},
	}
	r, err := s.Funding(q)
	if err != nil || len(r.CardRelief) != 1 || r.CardRelief[0].Ends != "2032-02-16" || r.Current.Total != r.Proposed.Total {
		t.Fatal(r, err)
	}
}
