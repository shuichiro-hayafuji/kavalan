package consult

import (
	"errors"
	"reflect"
	"testing"
)

func TestSuggestReviewConfirm(t *testing.T) {
	b := testBook(t)
	s := b.Snapshot()
	change := FactIntent{Update: true, Category: "rent", OriginalDate: "2032-02-13", Date: "2032-02-16"}
	out, e := s.Suggest(change, "")
	if e != nil || len(out.Rows) != 1 || out.Rows[0].Candidate.Select {
		t.Fatal(out, e)
	}
	c := out.Rows[0].Candidate
	c.Fact.Yen = yen(-62)
	c.Select = true
	r, e := b.ReviewFacts(Intake{Version: out.Version, Rows: []Candidate{c}})
	if e != nil || !reflect.DeepEqual(b.Snapshot(), s) || r.After.Forecast.Days[0].Closing != 92 || r.After.Forecast.Days[3].Closing != -17 {
		t.Fatal(r, e)
	}
	saved, e := b.Import(ConfirmImport{r.ID, r.Version, "move"})
	if e != nil || saved.Count != 1 || !reflect.DeepEqual(saved.Current, r.After) {
		t.Fatal(saved, e)
	}
	now := b.Snapshot()
	if len(now.Facts) != len(s.Facts) || now.Facts[0].Date != change.Date || now.Facts[0].Confidence != "estimated" || !reflect.DeepEqual(now.Budgets, s.Budgets) {
		t.Fatal(now)
	}
}

func TestIntentBoundaries(t *testing.T) {
	s := fixture()
	s.Evidence = map[string]Evidence{"a": {Source: "bank", Included: true}}
	s.AsOf = "2032-02-13T12:00:00+09:00"
	s.BalanceSource = "fixture"
	for _, v := range []FactIntent{{Category: "rent", Update: true, Date: s.End}, {Category: "cash", Date: "2032-02-31"}, {Category: "income", Update: true}, {Category: "rent", OriginalDate: s.Start}} {
		if _, err := s.Suggest(v, ""); !errors.Is(err, ErrCandidate) {
			t.Fatal(v, err)
		}
	}
	added, err := s.Suggest(FactIntent{Category: "income", Yen: yen(100)}, "")
	if err != nil || len(added.Rows) != 1 {
		t.Fatal(added, err)
	}
	c := added.Rows[0].Candidate
	c.Select = true
	r, _, _, err := s.inspect(Intake{Version: s.Version, Rows: []Candidate{c}})
	if err != nil || r.Before.Forecast.Days[3] != r.After.Forecast.Days[3] || r.After.Forecast.Excluded["fact/"+c.Fact.ID] != "日付未確認" {
		t.Fatal(r, err)
	}
}

func TestSuggestionPreservesClearedTransactions(t *testing.T) {
	for _, id := range []string{"csv/demo", "paired"} {
		s := fixture()
		s.Facts[0].ID = id
		s.Facts[0].Confidence = "confirmed"
		if id == "paired" {
			s.linked = map[string]string{id: "csv/demo"}
		}
		if _, err := s.Suggest(FactIntent{Category: s.Facts[0].Category, Update: true, Date: s.End}, id); !errors.Is(err, ErrCandidate) {
			t.Fatal("cannot move matched or imported actuals", id)
		}
	}
}
