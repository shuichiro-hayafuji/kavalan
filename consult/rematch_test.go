package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMatchCorrectionHTTP(t *testing.T) {
	for _, income := range []bool{true, false} {
		actual := Fact{ID: "csv/test", Category: "振替", Date: "2032-05-16", Yen: yen(-22), Confidence: "confirmed"}
		plan := Fact{ID: "manual/pay", Category: "固定費", Date: actual.Date, Yen: actual.Yen, Confidence: "estimated"}
		if income {
			actual.Yen = yen(25)
			plan.Category = "振替"
			plan.Date = "2032-05-15"
			plan.Yen = yen(21)
		}
		seed := Snapshot{Version: "seed", Opening: 100, Start: "2032-05-01", End: "2032-05-31", Anchor: 15, Facts: []Fact{plan}}
		primary, backup := privateDir(t), privateDir(t)
		b, err := OpenLocalBook(primary, backup, seed)
		if err != nil {
			t.Fatal(err)
		}
		d := Decision{CSV: actual.ID, Scheduled: plan.ID, Choice: "same"}
		r, err := b.ReviewFacts(Intake{Version: "seed", Rows: []Candidate{{Fact: actual, Select: true, Evidence: Evidence{Source: "bank/test"}}}, Decisions: []Decision{d}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = b.Import(ConfirmImport{r.ID, "seed", r.ID}); err != nil {
			t.Fatal(err)
		}
		h := App(func(req *http.Request, write bool) (*Book, error) {
			if (req.Method == "POST") != write {
				t.Error("wrong scope")
			}
			return b, nil
		}, nil)
		list := func(same bool) MatchList {
			t.Helper()
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/matches", nil))
			var l MatchList
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &l) != nil || len(l.Items) != 1 || l.Items[0].Same != same || l.Items[0].CSVSource != "bank/test" || l.Items[0].Scheduled.ID != plan.ID || l.Version != b.Snapshot().Version {
				t.Fatal(w.Code, w.Body.String())
			}
			return l
		}
		preview := func(in MatchChange, status int) MatchReview {
			t.Helper()
			data, _ := json.Marshal(in)
			w := request(h, "facts/rematch", string(data))
			var result MatchReview
			if w.Code != status || status == 200 && (json.Unmarshal(w.Body.Bytes(), &result) != nil || result.ID == "") {
				t.Fatal(w.Code, w.Body.String())
			}
			return result
		}
		for _, same := range []bool{false, true} {
			l := list(!same)
			in := MatchChange{l.Version, d}
			if !same {
				in.Choice = "distinct"
			}
			change := preview(in, 200)
			list(!same)
			b.Discard(change.ID)
			if _, e := b.Import(ConfirmImport{change.ID, l.Version, change.ID}); !errors.Is(e, ErrCandidate) {
				t.Fatal(e)
			}
			change = preview(in, 200)
			want := int64(100) + *actual.Yen
			if !same {
				want += *plan.Yen
			}
			if change.Updated.Same != same || change.Original.Same == same || change.After.Forecast.Days[15].Closing != want || change.Before.Forecast.Days[15].Closing == want {
				t.Fatal(change.Updated)
			}
			stale := preview(in, 200)
			confirm := ConfirmImport{change.ID, l.Version, change.ID}
			if _, e := b.Import(confirm); e != nil {
				t.Fatal(e)
			}
			if _, e := b.Import(ConfirmImport{stale.ID, l.Version, stale.ID}); !errors.Is(e, ErrStale) {
				t.Fatal(e)
			}
			b, err = OpenLocalBook(primary, backup, seed)
			if err != nil {
				t.Fatal(err)
			}
			if _, e := b.Import(confirm); e != nil {
				t.Fatal(e)
			}
			preview(in, 409)
			in.Version = list(same).Version
			preview(in, 422)
			in.Scheduled = "other"
			preview(in, 422)
			if len(b.Snapshot().Facts) != 2 {
				t.Fatal("changed facts")
			}
		}
	}
}

func TestMatchCorrectionRejectsConflictingLinks(t *testing.T) {
	a := Fact{ID: "csv/a", Category: "振替", Date: "2032-05-16", Yen: yen(-20), Confidence: "confirmed"}
	x, y := a, a
	x.ID = "manual/x"
	y.ID = "manual/y"
	s := Snapshot{Version: "v", Opening: 100, Start: "2032-05-01", End: "2032-05-31", Anchor: 15, Facts: []Fact{a, x, y}}
	if p, e := s.reconcileRows([]Decision{{CSV: a.ID, Scheduled: x.ID, Choice: "same"}, {CSV: a.ID, Scheduled: y.ID, Choice: "distinct"}}, map[string]bool{a.ID: true}); e != nil || len(p) > 0 {
		t.Fatal(p, e)
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	l, e := s.savedMatches()
	if e != nil || len(l.Items) != 2 || l.Items[1].CanLink {
		t.Fatal(l, e)
	}
	if _, e = b.ReviewMatch(MatchChange{"v", Decision{CSV: a.ID, Scheduled: y.ID, Choice: "same"}}); !errors.Is(e, ErrCandidate) {
		t.Fatal(e)
	}
	if b.Snapshot().linked[x.ID] != a.ID {
		t.Fatal("lost original")
	}
}

func TestMatchCorrectionProtectsPurchasesAndOpening(t *testing.T) {
	s := fixture()
	plan := s.Facts[0]
	actual := plan
	actual.ID = "csv/test"
	s.Facts = []Fact{plan, actual}
	s.Budgets = []Budget{{ID: "food", Category: "食品", Start: s.Start, End: s.End, Mode: "daily", Limit: 70, Spent: 70}}
	s.Purchases = []Purchase{{"one", "food", s.Start, "debit", plan.ID, "食品A", 35}, {"two", "food", s.Start, "debit", actual.ID, "食品B", 35}}
	d := Decision{CSV: actual.ID, Scheduled: plan.ID, Choice: "distinct"}
	if p, e := s.reconcileRows([]Decision{d}, map[string]bool{actual.ID: true}); e != nil || len(p) != 0 {
		t.Fatal(e, p)
	}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	d.Choice = "same"
	if _, e = b.ReviewMatch(MatchChange{s.Version, d}); !errors.Is(e, ErrCandidate) {
		t.Fatal("combined purchases exceed payment", e)
	}
	if len(b.Snapshot().linked) != 0 {
		t.Fatal("unexpected link")
	}
	s.Purchases = nil
	s.Budgets = nil
	s.AsOf = s.Start + "T09:00:00+09:00"
	s.BalanceSource = "test"
	s.Evidence = map[string]Evidence{plan.ID: {Included: true, Source: "test"}}
	b, e = NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	r, e := b.ReviewMatch(MatchChange{s.Version, d})
	if e != nil || r.Original.CSVIncluded || !r.Updated.CSVIncluded || r.After.Forecast.Days[0].Closing != 100 {
		t.Fatal(r, e)
	}
	saved, e := b.Import(ConfirmImport{r.ID, r.Version, r.ID})
	if e != nil {
		t.Fatal(e)
	}
	d.Choice = "distinct"
	r, e = b.ReviewMatch(MatchChange{saved.Version, d})
	if e != nil || !r.Updated.CSVIncluded || !r.Updated.ScheduledIncluded || r.After.Forecast.Days[0].Closing != 100 {
		t.Fatal(r, e)
	}
}
