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
	q := FundingRequest{"v", "2032-02-16", []Deferral{{"home", "2032-02-16", 12, 2}}}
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
	q := FundingRequest{"v", "", []Deferral{{"food", "2032-03-01", 9, 0}, {"home", "2032-02-15", 20, 0}}}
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
		if _, e := s.Funding(FundingRequest{"v", "", []Deferral{m}}); !errors.Is(e, ErrChange) {
			t.Fatal(m, e)
		}
	}
	m := Deferral{"home", "2032-02-14", 1, 0}
	if _, e := s.Funding(FundingRequest{"v", "", []Deferral{m, m}}); !errors.Is(e, ErrChange) {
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
