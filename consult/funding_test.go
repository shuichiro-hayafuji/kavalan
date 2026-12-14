package consult

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func fundingFixture() Snapshot {
	return Snapshot{Version: "v", Opening: 10, Anchor: 15, Start: "2032-02-13", End: "2032-03-17", Facts: []Fact{
		{"pay", "給与", "2032-02-15", yen(6), "estimated"},
		{"later", "固定費", "2032-03-15", yen(-5), "confirmed"},
	}, Budgets: []Budget{{"home", "日用品", "2032-02-13", "2032-02-14", 23, 3, "dated", "2032-02-13"}}}
}
func TestFundingMovesOnlyUnspent(t *testing.T) {
	s := fundingFixture()
	initial := clone(s)
	q := FundingRequest{Version: "v", AvailableFrom: "2032-02-16", Moves: []Deferral{{"home", "2032-02-16", 12, 2}}}
	r, e := s.Funding(q)
	if e != nil {
		t.Fatal(e)
	}
	a, b := r.Current, r.Proposed
	if a.Total != 10 || a.BeforeAvailable != 10 || a.Periods[0].FirstGap != "2032-02-13" || a.Periods[1].Additional != 0 || a.Periods[2].Additional != 0 || len(a.Deadlines) != 1 {
		t.Fatal(a)
	}
	if b.Total != 11 || b.BeforeAvailable != 0 || b.Periods[0].FirstGap != "" || b.Periods[0].Closing != 2 || b.Periods[1].Additional != 6 || b.Periods[2].Additional != 5 || b.Periods[2].Closing != -11 {
		t.Fatal(b)
	}
	want := []Deadline{{"2032-02-16", 6, 6}, {"2032-03-15", 5, 11}}
	if !reflect.DeepEqual(b.Deadlines, want) || !reflect.DeepEqual(initial, s) {
		t.Fatal(b.Deadlines)
	}
}
func TestFundingDailyMultiple(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"food", "食費", "2032-02-13", "2032-02-14", 9, 0, "daily", ""})
	q := FundingRequest{Version: "v", Moves: []Deferral{{"food", "2032-03-01", 9, 0}, {"home", "2032-02-15", 20, 0}}}
	r, e := s.Funding(q)
	if e != nil || r.Current.Periods[0].Closing != -19 || r.Proposed.Periods[0].Closing != 10 || r.Proposed.Periods[2].Closing != r.Current.Periods[2].Closing || len(r.Proposed.DebitRisks) != 1 || r.Proposed.DebitRisks[0].Additional != 10 {
		t.Fatal(r, e)
	}
	s.Opening = 100
	ok, e := s.Funding(q)
	if e != nil || ok.Current.Total != 0 || len(ok.Proposed.Deadlines) != 0 || ok.Proposed.Periods[0].FirstGap != "" {
		t.Fatal(e)
	}
}
func TestFundingReject(t *testing.T) {
	s := fundingFixture()
	for _, m := range []Deferral{
		{"home", "2032-03-18", 5, 0}, {"home", "2032-02-13", 1, 0}, {"home", "2032-02-30", 1, 0}, {"home", "2032-02-14", 21, 0}, {"home", "2032-02-14", 1, -2}, {"home", "2032-02-14", 0, 0}, {"missing", "2032-02-14", 1, 0},
	} {
		if _, e := s.Funding(FundingRequest{Version: "v", Moves: []Deferral{m}}); !errors.Is(e, ErrChange) {
			t.Fatal(m, e)
		}
	}
	m := Deferral{"home", "2032-02-14", 1, 0}
	if _, e := s.Funding(FundingRequest{Version: "v", Moves: []Deferral{m, m}}); !errors.Is(e, ErrChange) {
		t.Fatal(e)
	}
}
func TestFundingTransport(t *testing.T) {
	b, e := NewBook(fundingFixture())
	if e != nil {
		t.Fatal(e)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("unexpected write")
		}
		return b, nil
	}, nil)
	body := `{"Version":"v","Moves":[{"BudgetID":"home","Amount":10,"Payment":"2032-02-16"}]}`
	for input, code := range map[string]int{body: 200, `{"Version":"old"}`: 409, `{"Version":"v","Moves":[{}]}`: 422, `{"Version":"v","Save":true}`: 400} {
		w := request(h, "consult/funding", input)
		if w.Code != code {
			t.Fatal(input, w.Code)
		}
	}
	reply, e := b.Snapshot().Discuss(context.Background(), "手取り", func(_ context.Context, t Turn) (string, error) {
		if len(t.History) == 0 {
			return `{"Funding":` + body + `}`, nil
		}
		var result FundingResult
		if err := json.Unmarshal([]byte(t.History[0].Result), &result); err != nil || result.Proposed.Periods[0].Closing != 0 {
			return "", ErrStep
		}
		return `{"Answer":"試算"}`, nil
	})
	if e != nil || len(reply.Funding) != 1 || len(reply.Proposals) != 0 || !reflect.DeepEqual(b.Snapshot(), fundingFixture()) {
		t.Fatal(e)
	}
}

func TestDelayedIncome(t *testing.T) {
	s := fundingFixture()
	s.Opening = 21
	s.Facts = append(s.Facts, Fact{"due", "固定費", "2032-02-15", yen(-7), "confirmed"}, Fact{"unknown", "給与", "2032-02-15", yen(99), "unknown"}, Fact{"cost", "費用", "2032-02-15", yen(-1), "estimated"})
	initial := clone(s)
	q := FundingRequest{Version: "v", AvailableFrom: "2032-02-16", Delays: []IncomeDelay{{FactID: "pay", Date: "2032-02-16"}}}
	r, e := s.Funding(q)
	if e != nil || r.Current.Total != 6 || r.Proposed.Total != 7 || r.Proposed.BeforeAvailable != 7 || r.Proposed.Deadlines[0].Date != "2032-02-15" || r.Proposed.Periods[1].Closing != r.Current.Periods[1].Closing || r.Delays[0].Original != "2032-02-15" {
		t.Fatal(e, r)
	}
	q.Delays = []IncomeDelay{{FactID: "pay", Exclude: true}}
	q.Moves = []Deferral{{BudgetID: "home", Payment: "2032-02-17", Amount: 10, Fee: 1}}
	r, e = s.Funding(q)
	if e != nil || r.Proposed.Total != 13 || r.Proposed.BeforeAvailable != 0 || r.Proposed.Deadlines[0].Date != "2032-02-17" || !reflect.DeepEqual(initial, s) {
		t.Fatal(e, r)
	}
	for _, d := range []IncomeDelay{{"unknown", "", true}, {"cost", "", true}, {"due", "", true}, {"pay", "", false}, {"pay", "2032-02-15", false}, {"pay", "2032-02-30", false}, {"pay", "2032-03-18", false}, {"pay", "2032-02-16", true}} {
		if _, err := s.Funding(FundingRequest{Version: "v", Delays: []IncomeDelay{d}}); !errors.Is(err, ErrChange) {
			t.Fatal(d, err)
		}
	}
	q.Delays = append(q.Delays, q.Delays[0])
	if _, err := s.Funding(q); !errors.Is(err, ErrChange) {
		t.Fatal(err)
	}
}

func TestDelayEligibleIncome(t *testing.T) {
	s := fundingFixture()
	s.AsOf = s.Start + "T00:00:00+09:00"
	s.BalanceSource = "fixture"
	s.Facts = append(s.Facts,
		Fact{"bank", "給与", s.Start, yen(200), "confirmed"},
		Fact{"matched", "給与", s.Start, yen(200), "estimated"},
		Fact{"cleared", "給与", s.Start, yen(5), "confirmed"},
		Fact{"bonus", "賞与", s.Start, yen(20), "estimated"},
		Fact{"later-pay", "給与", "2032-03-15", yen(50), "confirmed"},
		Fact{"past", "給与", "2032-02-12", yen(50), "estimated"},
		Fact{"undated", "給与", "", yen(50), "unknown"})
	s.Evidence = map[string]Evidence{"cleared": {Included: true}}
	s.linked = map[string]string{"matched": "bank"}
	o, e := s.Cashflow()
	if e != nil || len(o.EstimatedIncome) != 2 || o.EstimatedIncome[0].ID != "bonus" || o.EstimatedIncome[1].ID != "pay" {
		t.Fatal(o.EstimatedIncome, e)
	}
	data, e := s.Select(Query{"estimated_income", s.Start, s.End, "給与"})
	if e != nil || len(data.Facts) != 1 || data.Facts[0].ID != "pay" {
		t.Fatal(data, e)
	}
	for _, id := range []string{"bank", "matched", "cleared", "later-pay", "past", "undated"} {
		if _, e := s.Funding(FundingRequest{Version: "v", Delays: []IncomeDelay{{FactID: id, Exclude: true}}}); !errors.Is(e, ErrChange) {
			t.Fatal(id, e)
		}
	}
	r, e := s.Funding(FundingRequest{Version: "v", Delays: []IncomeDelay{{FactID: "bonus", Exclude: true}, {FactID: "pay", Date: "2032-03-01"}}})
	if e != nil || len(r.Delays) != 2 || r.Current.Periods[0].Closing-r.Proposed.Periods[0].Closing != 20 {
		t.Fatal(r, e)
	}
}
