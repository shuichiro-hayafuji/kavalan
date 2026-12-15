package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestTrialIncomeFromChat(t *testing.T) {
	s := fundingFixture()
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "副業の入金を試算", cardSteps(t, `{"Funding":{"Version":"v","AvailableFrom":"2032-02-13","TrialNet":8}}`, `{"Answer":"試算しました"}`))
	if e != nil || r.TrialIncome == nil || r.TrialIncome.Version != s.Version || !reflect.DeepEqual(s, book.Snapshot()) {
		t.Fatal(e, r.Text)
	}
	c := r.TrialIncome.Row.Candidate
	if c.Fact.Category != "副業" || c.Fact.Date != s.Start || c.Fact.Confidence != "estimated" || *c.Fact.Yen != 8 || c.Distinct || c.Evidence.Included || !c.Select || strings.Contains(th.previous[0], c.Fact.ID) {
		t.Fatal(c)
	}
	intake := Intake{Version: s.Version, Rows: []Candidate{c}}
	draft, e := book.ReviewFacts(intake)
	if e != nil || draft.ID == "" || coverage(draft.After).Total != 2 {
		t.Fatal(e)
	}
	book.Discard(draft.ID)
	if !reflect.DeepEqual(s, book.Snapshot()) {
		t.Fatal("破棄後の変更")
	}
	intake.Rows[0].Fact.Yen = yen(7)
	draft, e = book.ReviewFacts(intake)
	if e != nil || draft.ID == "" || coverage(draft.After).Total != 3 {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		saved, e := book.Import(ConfirmImport{draft.ID, draft.Version, "commit"})
		if e != nil || saved.Count != 1 || coverage(saved.Current).Total != 3 {
			t.Fatal(e, saved.Count)
		}
	}
	after := book.Snapshot()
	if len(after.Facts) != len(s.Facts)+1 || !reflect.DeepEqual(s.Budgets, after.Budgets) || !reflect.DeepEqual(s.Facts, after.Facts[:len(s.Facts)]) {
		t.Fatal(after)
	}
	if _, e := book.ReviewFacts(intake); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
}

func TestTrialIncomeOverlap(t *testing.T) {
	s := fundingFixture()
	q := FundingRequest{Version: s.Version, AvailableFrom: s.Facts[0].Date, TrialNet: yen(6)}
	for _, distinct := range []bool{false, true} {
		f, e := s.funding(q, distinct)
		if e != nil {
			t.Fatal(e)
		}
		r := Reply{Version: s.Version, Funding: []FundingResult{f}}
		r.trialIncomeChoice(s)
		if !distinct {
			if r.TrialIncome != nil {
				t.Fatal("保留中の入金")
			}
			continue
		}
		if r.TrialIncome == nil || r.TrialIncome.Row.Status != "review" || r.TrialIncome.Row.Candidate.Distinct || len(r.TrialIncome.Row.Matches) != 1 {
			t.Fatal(r.TrialIncome)
		}
		b, _ := NewBook(s)
		draft, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{r.TrialIncome.Row.Candidate}})
		if e != nil || draft.ID != "" {
			t.Fatal(e, draft.ID)
		}
	}
	q.ExcludeEstimatedIncome = true
	f, e := s.Funding(q)
	if e != nil {
		t.Fatal(e)
	}
	r := Reply{Version: s.Version, Funding: []FundingResult{f}}
	r.trialIncomeChoice(s)
	if r.TrialIncome == nil || r.TrialIncome.Row.Status != "review" {
		t.Fatal(r.TrialIncome)
	}
}

func TestFundingIncomeEndpoint(t *testing.T) {
	s := fundingFixture()
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("試算での書き込み")
		}
		return b, nil
	}, nil)
	for _, tc := range []struct{ extra, status string }{
		{"", ""},
		{`,"TrialNet":6`, ""},
		{`,"TrialNet":6,"DistinctTrial":true`, "review"},
		{`,"TrialNet":8`, "new"},
	} {
		w := request(h, "consult/funding", `{"Version":"v","AvailableFrom":"2032-02-15"`+tc.extra+"}")
		var out struct {
			FundingResult
			TrialIncome *TrialIncome
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body)
		}
		c := out.TrialIncome
		if tc.status == "" {
			if c != nil {
				t.Fatal("未指定または保留中の手取り", tc.extra)
			}
			continue
		}
		if c == nil || c.Version != s.Version || c.Row.Status != tc.status || c.Row.Candidate.Distinct || c.Row.Candidate.Fact.Date != out.AvailableFrom || !reflect.DeepEqual(c.Row.Candidate.Fact.Yen, out.TrialNet) {
			t.Fatal(tc.extra, c)
		}
		if out.DistinctTrial {
			in := Intake{Version: c.Version, Rows: []Candidate{c.Row.Candidate}}
			d, err := b.ReviewFacts(in)
			if err != nil || d.ID != "" {
				t.Fatal(err, d.ID)
			}
			in.Rows[0].Distinct = true
			d, err = b.ReviewFacts(in)
			if err != nil || d.ID == "" {
				t.Fatal(err, d.ID)
			}
			b.Discard(d.ID)
		}
	}
	if w := request(h, "consult/funding", `{"Version":"old","AvailableFrom":"2032-02-15","TrialNet":8}`); w.Code != 409 || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal(w.Code)
	}
}
