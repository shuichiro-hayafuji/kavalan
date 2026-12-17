package consult

import (
	"strings"
	"testing"
)

const increasesQuery = `{"Query":{"Kind":"recurring_increase","Start":"2032-03-15","End":"2032-08-14"}}`
const dueRequest = `{"IncreaseFunding":{"Version":"v","Through":"2032-04-12"}}`

func TestIncreaseStepScope(t *testing.T) {
	s := increaseSample()
	replace := func(x string) string { return strings.Replace(dueRequest, "2032-04-12", x, 1) }
	extra := func(x string) string { return strings.TrimSuffix(dueRequest, "}}") + "," + x + "}}" }
	for _, steps := range [][]string{
		{dueRequest},
		{increasesQuery, replace("2032-03-20")},
		{increasesQuery, replace("2032-05-15")},
		{increasesQuery, replace("2032-09-01")},
		{increasesQuery, extra(`"TrialNet":1`)},
		{increasesQuery, extra(`"AvailableFrom":"2032-04-12","TrialNet":0`)},
		{increasesQuery, extra(`"AvailableFrom":"2032-04-12","TrialNet":1000000000`)},
		{increasesQuery, extra(`"AvailableFrom":"2032-08-15"`)},
		{increasesQuery, extra(`"AvailableFrom":"2032-04-31"`)},
		{increasesQuery, extra(`"DistinctTrial":true`)},
		{increasesQuery, dueRequest, `{"Funding":{"Version":"v"}}`},
		{increasesQuery, `{"Query":{"Kind":"recurring_increase","Start":"2032-07-01","End":"2032-08-14"}}`, dueRequest},
		{increasesQuery, `{"Query":{"Kind":"facts","Start":"2032-03-15","End":"2032-03-16"}}`, dueRequest},
	} {
		if _, e := s.Discuss(t.Context(), "調べて", cardSteps(t, steps...)); e != ErrStep {
			t.Fatal(steps, e)
		}
	}
	if _, e := s.Discuss(t.Context(), "調べて", cardSteps(t, increasesQuery, strings.Replace(dueRequest, `"v"`, `"old"`, 1))); e != ErrStale {
		t.Fatal(e)
	}
	if _, e := s.Discuss(t.Context(), "調べて", cardSteps(t, increasesQuery, dueRequest, dueRequest, dueRequest, dueRequest, dueRequest, dueRequest)); e != ErrLimit {
		t.Fatal(e)
	}
}

func TestIncreaseStepHeld(t *testing.T) {
	s := increaseSample()
	s.Facts = []Fact{{ID: "private", Category: "入金", Date: "2032-04-10", Yen: yen(40), Confidence: "estimated"}}
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "引落までに必要な分を確認", cardSteps(t, increasesQuery, `{"IncreaseFunding":{"Version":"v","Through":"2032-04-12","AvailableFrom":"2032-04-10","TrialNet":40}}`))
	if e != nil || len(r.Funding) != 1 || r.Funding[0].HeldTrial == nil || r.TrialIncome != nil || r.LocalPreview {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 1, "別の収入として再試算", nil)
	if e != nil || len(r.Funding) != 1 || !r.Funding[0].DistinctTrial || !r.LocalPreview || r.Funding[0].Through != "2032-04-12" {
		t.Fatal(r.Text, e)
	}
}

func TestIncreaseStepSummary(t *testing.T) {
	s := increaseSample()
	s.Facts = []Fact{
		{ID: "a", Category: "出金", Date: "2032-03-16", Yen: yen(-7), Confidence: "confirmed"},
		{ID: "b", Category: "入金", Date: "2032-04-12", Yen: yen(20), Confidence: "estimated"},
		{ID: "c", Category: "出金", Date: "2032-04-12", Yen: yen(-32), Confidence: "confirmed"},
		{ID: "d", Category: "未定", Date: "2032-04-13", Yen: nil, Confidence: "unknown"},
	}
	s.Budgets = []Budget{{"food", "食費", s.Start, "2032-04-12", 0, 0, "daily", ""}}
	report, e := s.Select(Query{"recurring_increase", s.Start, s.End, ""})
	if e != nil {
		t.Fatal(e)
	}
	r, result, e := s.increaseStep(report.Increases, increaseRequest{Version: s.Version, Through: "2032-04-12", AvailableFrom: "2032-04-10", TrialNet: yen(10)})
	p := result.Current
	if e != nil || p.Total != 9 || p.BeforeAvailable != 7 || p.First == nil || p.First.Date != "2032-03-16" || p.FirstAfterAvailable == nil || p.FirstAfterAvailable.Additional != 2 || p.FirstDebitRisk == nil || p.FirstDebitRisk.Date != "2032-04-12" || result.WithoutEstimated.Total != 29 || result.UnknownFacts != 0 || len(s.budgetGapsThrough(result.Through)) != 0 || !result.Pending || !strings.Contains(r.Text, "暫定") {
		t.Fatalf("%+v %+v %v", result, p, e)
	}
}
