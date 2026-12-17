package consult

import (
	"reflect"
	"testing"
)

func TestCardRisk(t *testing.T) {
	s := Snapshot{Version: "r", Start: "2032-02-01", End: "2032-03-31", Opening: 35, Anchor: 15}
	s.Schedule.Rules = []Series{cardSeries("split"), cardSeries("known"), cardSeries("covered")}
	s.Schedule.Bills = []Bill{
		{Card: "A", Payment: "2032-02-15", Amount: 20, Included: map[string]int64{"known/2032-02": 0, "covered/2032-02": 20}},
		{Card: "A", Payment: "2032-03-15", Amount: 5, Included: map[string]int64{"split/2032-02": 5}},
	}
	plan, err := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range plan.Rows {
		s.Facts = append(s.Facts, r.Fact)
	}
	s.Facts = append(s.Facts, Fact{ID: "extra", Category: "extra", Date: "2032-02-15", Yen: yen(25), Confidence: "estimated"}, Fact{ID: "x", Category: "x", Date: "2032-02-15", Yen: yen(-100), Confidence: "unknown"})
	s.Budgets = []Budget{{ID: "food", Category: "food", Mode: "dated", Start: s.Start, End: s.End, Payment: "2032-02-17", Limit: 10}}
	before := clone(s)
	v, err := s.Cashflow()
	if err != nil || v.CardRisk == nil {
		t.Fatal(err)
	}
	a := v.AwaitingExpenses
	if a == nil || a.Count != 2 || a.Amount != 115 || a.Items[0].Card != "A" || a.Items[0].Amount != 15 || a.Planned.Total != 110 || a.Planned.First != "2032-02-15" || a.Required.Total != 100 {
		t.Fatal(a)
	}
	combined, err := s.Funding(FundingRequest{Version: s.Version, IncludeAwaitingExpenses: true})
	if err != nil || combined.PendingCount != a.Count || combined.PendingAmount != a.Amount || !reflect.DeepEqual(combined.Proposed.Deadlines, a.Planned.Deadlines) {
		t.Fatal(err, combined)
	}
	limited, err := s.balanceExpenses("2032-02-15")
	if err != nil || limited.PendingCount != 2 || limited.PendingAmount != 115 || limited.Proposed.Total != 95 || limited.Proposed.Periods[1].Closing != -95 {
		t.Fatal(err, limited)
	}
	early, err := s.balanceExpenses("2032-02-14")
	if err != nil || early.PendingCount != 0 || early.Proposed.Total != 0 {
		t.Fatal(err, early)
	}
	risk := v.CardRisk
	if risk.Count != 1 || risk.Amount != 15 || risk.Charges[0].Category != "split" || risk.Charges[0].Payment != "2032-02-15" {
		t.Fatal(risk)
	}
	if risk.Required.Total != 0 || risk.Required.FirstDebit == nil || risk.Required.FirstDebit.Without != 20 || risk.Required.FirstDebit.Current != 5 {
		t.Fatal(risk.Required)
	}
	if risk.Planned.CurrentFirst != "" || risk.Planned.First != "2032-02-17" || risk.Planned.Total != 10 || risk.Planned.FirstExtra == nil || risk.Planned.FirstExtra.Without != 5 || v.PlannedFunding.Total != 0 || v.WithoutIncome.Planned.Total != 20 || !reflect.DeepEqual(before, s) {
		t.Fatal(risk.Planned, v.WithoutIncome)
	}
	only := clone(s)
	only.Facts = only.Facts[:len(only.Facts)-1]
	if view, e := only.Cashflow(); e != nil || view.AwaitingExpenses != nil || !reflect.DeepEqual(view.CardRisk, risk) {
		t.Fatal(e, view.CardRisk)
	}
	s.ForecastStart, s.AsOf, s.BalanceSource = "2032-02-16", "2032-02-16T00:00:00+09:00", "test"
	if out, err := s.Cashflow(); err != nil || out.CardRisk != nil {
		t.Fatal(err, out.CardRisk)
	}
	s.ForecastStart, s.AsOf, s.BalanceSource = "", "", ""
	s.Facts[2].Yen = yen(-200)
	if out, err := s.Cashflow(); err != nil || out.CardRisk != nil {
		t.Fatal(err, out.CardRisk)
	}
}

func TestCardRiskMatchesExplicitSeparatePayment(t *testing.T) {
	s := Snapshot{Version: "r", Start: "2032-02-01", End: "2032-03-31", Opening: 20, Anchor: 15}
	late := cardSeries("late")
	late.MonthsLater = 1
	s.Schedule.Rules = []Series{late, cardSeries("early")}
	s.Schedule.Bills = []Bill{{Card: "A", Payment: "2032-03-16", Amount: 2}, {Card: "A", Payment: "2032-02-16", Amount: 3}}
	view := func() Overview {
		t.Helper()
		plan, err := BuildSchedule(s.Start, s.End, s.Schedule.Rules, s.Schedule.Bills)
		if err != nil {
			t.Fatal(err)
		}
		s.Facts = nil
		for _, r := range plan.Rows {
			s.Facts = append(s.Facts, r.Fact)
		}
		v, err := s.Cashflow()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	initial := view()
	risk := initial.CardRisk
	if risk == nil || risk.Amount != 40 || risk.Count != 2 || risk.Charges[0].Category != "early" || risk.Required.First != "2032-02-16" {
		t.Fatal(risk)
	}
	s.Schedule.Bills[0].Included = map[string]int64{"late/2032-02": 0}
	s.Schedule.Bills[1].Included = map[string]int64{"early/2032-02": 0}
	final := view()
	if final.CardRisk != nil || !reflect.DeepEqual(risk.Required.Deadlines, final.RequiredFunding.Deadlines) || !reflect.DeepEqual(risk.Planned.Periods, final.PlannedFunding.Periods) {
		t.Fatal(risk, final.PlannedFunding)
	}
}
