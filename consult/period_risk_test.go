package consult

import (
	"strings"
	"testing"
)

func TestPeriodRiskRecovery(t *testing.T) {
	s := Snapshot{Version: "v", Anchor: 15, Start: "2032-04-15", End: "2032-04-20", Opening: 100,
		Facts: []Fact{
			{ID: "a", Category: "出金", Date: "2032-04-16", Yen: yen(-110), Confidence: "confirmed"},
			{ID: "b", Category: "出金", Date: "2032-04-17", Yen: yen(-20), Confidence: "confirmed"},
			{ID: "c", Category: "入金", Date: "2032-04-19", Yen: yen(75), Confidence: "estimated"},
			{ID: "d", Category: "出金", Date: "2032-04-19", Yen: yen(-10), Confidence: "confirmed"},
			{ID: "e", Category: "入金", Date: "2032-04-20", Yen: yen(55), Confidence: "confirmed"},
			{ID: "f", Category: "出金", Date: "2032-04-20", Yen: yen(-80), Confidence: "confirmed"},
		}, Budgets: []Budget{{"g", "予算", "2032-04-15", "2032-04-20", 5, 0, "dated", "2032-04-15"}}}
	query := func(start, end string) CashPeriod {
		t.Helper()
		r, e := s.Select(Query{Kind: "period_cash", Start: "2032-04-" + start, End: "2032-04-" + end})
		if e != nil || r.BalanceDates == nil || len(r.BalanceDates.Cash) != 1 {
			t.Fatal(e, r)
		}
		return r.BalanceDates.Cash[0]
	}
	p := query("15", "20")
	a, b := p.RequiredRisk, p.PlannedRisk
	if p.RequiredClosing != "10" || p.PlannedClosing != "5" || a.Closing == nil || *a.Closing != (GapRange{FirstDate: "2032-04-16", WorstDate: "2032-04-17", First: 10, Maximum: 30, Days: 3}) || b.Closing == nil || b.Closing.Maximum != 35 || b.Additional != 35 || b.FirstAdditional != "2032-04-16" {
		t.Fatal(p, a.Closing, b.Closing)
	}
	if a.DebitFirst == nil || *a.DebitFirst != (GapRange{FirstDate: "2032-04-19", WorstDate: "2032-04-20", First: 40, Maximum: 45, Days: 2}) || b.DebitFirst == nil || b.DebitFirst.Maximum != 50 || b.Additional == b.DebitFirst.Maximum {
		t.Fatal(a.DebitFirst, b.DebitFirst)
	}
	for _, want := range []string{"初回は2032-04-16に10円", "最大は2032-04-17に35円", "出金が先なら", "2032-04-20に50円", "\n予算込み"} {
		if !strings.Contains(p.riskDescription(), want) {
			t.Fatal(p.riskDescription())
		}
	}
	q := query("17", "18")
	if q.RequiredRisk.Prior != 10 || q.RequiredRisk.Additional != 20 || q.RequiredRisk.FirstAdditional != "2032-04-17" || q.RequiredRisk.DebitFirst != nil || !strings.Contains(q.riskDescription(), "追加で計20円必要") {
		t.Fatal(q)
	}
	q = query("18", "18")
	if q.PlannedRisk.Prior != 35 || q.PlannedRisk.Additional != 0 || q.PlannedRisk.FirstAdditional != "" || !strings.Contains(q.riskDescription(), "追加補填は不要") {
		t.Fatal(q)
	}
	q = query("19", "20")
	if q.RequiredRisk.Closing != nil || q.RequiredRisk.DebitFirst == nil || q.RequiredRisk.Additional != 0 || strings.Contains(q.riskDescription(), "不足なし") {
		t.Fatal(q)
	}
	q = query("15", "15")
	if q.PlannedRisk != (CashRisk{}) || !strings.Contains(q.riskDescription(), "両条件とも　不足なし") {
		t.Fatal(q)
	}
}

func TestPeriodRiskCarry(t *testing.T) {
	s := fundingFixture()
	o := checkPeriodBalances(t, s)
	r, e := s.Select(Query{Kind: "period_cash", Start: s.Start, End: s.End})
	if e != nil || len(r.BalanceDates.Cash) != 3 {
		t.Fatal(e)
	}
	for i, p := range r.BalanceDates.Cash {
		risk := p.PlannedRisk
		want := o.PlannedFunding.Periods[i]
		if risk.Closing == nil || risk.Closing.FirstDate != want.FirstGap || risk.Closing.Maximum != want.MaxGap || risk.Closing.WorstDate != want.WorstDate || risk.Additional != want.Additional || risk.Prior+risk.Additional != want.Cumulative {
			t.Fatal(i, risk, want)
		}
		if p.RequiredRisk.Closing != nil {
			t.Fatal(p)
		}
	}
}
