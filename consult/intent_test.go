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

func TestConfirmEstimateCollision(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts, Fact{ID: "pay2", Category: "給与", Date: "2032-02-15", Yen: yen(7), Confidence: "estimated"}, Fact{ID: "already", Category: "給与", Date: "2032-02-16", Yen: yen(8), Confidence: "confirmed"})
	v := FactIntent{Update: true, Confirm: true, OriginalDate: "2032-02-15", Category: "給与", Date: "2032-02-16", Yen: yen(8)}
	out, e := s.Suggest(v, "")
	if e != nil || len(out.Options) != 2 || len(out.Rows) != 0 {
		t.Fatal(out, e)
	}
	out, e = s.Suggest(v, "pay")
	if e != nil || len(out.Rows) != 1 || out.Rows[0].Status != "review" {
		t.Fatal(out, e)
	}
	row := out.Rows[0].Candidate
	row.Select = true
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	rev, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{row}})
	if e != nil || rev.ID != "" || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal(rev.ID, e)
	}
}

func TestFundingBeforeConfirmingDelayedIncome(t *testing.T) {
	s := fundingFixture()
	s.Budgets[0].Payment = "2032-02-15"
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	suggested, err := s.Suggest(FactIntent{Category: "給与", Update: true, Confirm: true, OriginalDate: "2032-02-15", Date: "2032-02-16", Yen: yen(7)}, "pay")
	if err != nil || len(suggested.Rows) != 1 {
		t.Fatal(err)
	}
	row := suggested.Rows[0].Candidate
	row.Select = true
	in := Intake{Version: s.Version, Rows: []Candidate{row}}
	for _, save := range []bool{false, true} {
		rev, err := b.ReviewFacts(in)
		if err != nil || rev.ID == "" || !reflect.DeepEqual(b.Snapshot(), s) {
			t.Fatal(err)
		}
		before, after := rev.Before.Funding, rev.After.Funding
		if before == nil || after == nil || *before != (FundingSummary{Coverage{9, "2032-02-15"}, 1}) || *after != (FundingSummary{Coverage{10, "2032-02-15"}, 0}) {
			t.Fatal(before, after)
		}
		if rev.Before.Forecast.Days[2].Additional != 4 || rev.After.Forecast.Days[2].Additional != 10 || rev.After.Forecast.Periods[2].Additional != 0 {
			t.Fatal("期限ごとの追加額")
		}
		c := ConfirmImport{rev.ID, rev.Version, "confirm-income"}
		if !save {
			b.Discard(rev.ID)
			if _, err = b.Import(c); !errors.Is(err, ErrCandidate) || !reflect.DeepEqual(b.Snapshot(), s) {
				t.Fatal(err)
			}
			continue
		}
		saved, err := b.Import(c)
		if err != nil || !reflect.DeepEqual(saved.Current, rev.After) {
			t.Fatal(err)
		}
		replay, err := b.Import(c)
		if err != nil || !reflect.DeepEqual(replay, saved) {
			t.Fatal(err)
		}
	}
}

func TestFundingDeadlineMovesAcrossAnchor(t *testing.T) {
	s := fundingFixture()
	s.Facts[1].Yen = yen(-7)
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	c := Candidate{Fact: Fact{ID: "csv/test", Category: "入金", Date: "2032-02-13", Yen: yen(10), Confidence: "confirmed"}, Evidence: Evidence{Source: "テスト明細"}, Select: true}
	r, err := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{c}})
	if err != nil || r.ID == "" || r.Before.Funding.FirstDeadline != s.Start || r.After.Funding.Coverage != (Coverage{1, "2032-03-15"}) {
		t.Fatal(err)
	}
	c.Fact.Yen = yen(11)
	r, err = b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{c}})
	if err != nil || r.ID == "" || r.After.Funding.Coverage != (Coverage{}) {
		t.Fatal(err)
	}
}

func TestPendingChoiceScope(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts,
		Fact{ID: "unpriced", Category: "salary", Date: "", Yen: nil, Confidence: "unknown"},
		Fact{ID: "reverse", Category: "salary", Date: "", Yen: yen(-1), Confidence: "unknown"},
		Fact{ID: "dated", Category: "salary", Date: s.Start, Yen: yen(47), Confidence: "unknown"},
		Fact{ID: "csv/pending", Category: "salary", Date: "", Yen: yen(50), Confidence: "unknown"},
		Fact{ID: "linked", Category: "salary", Date: "", Yen: yen(50), Confidence: "unknown"})
	s.linked = map[string]string{"linked": "csv/pending"}
	s.Evidence = map[string]Evidence{"b": {Source: "申告"}}
	v := FactIntent{Category: "salary", Yen: yen(47), Date: s.Start}
	out, err := s.Suggest(v, "")
	if err != nil || len(out.Rows) != 3 {
		t.Fatal(out, err)
	}
	if out.Rows[0].Before != nil || out.Rows[1].Before.ID != "b" || out.Rows[1].BeforeEvidence.Source != "申告" || out.Rows[2].Before.ID != "unpriced" {
		t.Fatal(out)
	}
	for _, r := range out.Rows {
		if r.Candidate.Select || r.Candidate.Distinct || len(r.Matches) != 1 || r.Matches[0] != "dated" || r.Status != "review" {
			t.Fatal(r)
		}
	}
	v.Date = ""
	if out, err = s.Suggest(v, ""); err != nil || len(out.Rows) != 1 || out.Rows[0].Before != nil {
		t.Fatal(out, err)
	}
}

func TestSuggestMissingDebitOnlyOnSameDate(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "earlier", Category: "bill", Date: s.Start, Yen: nil, Confidence: "unknown"}, Fact{ID: "zero", Category: "bill", Date: s.End, Yen: yen(0), Confidence: "unknown"}, Fact{ID: "priced", Category: "bill", Date: s.End, Yen: yen(-2), Confidence: "unknown"}, Fact{ID: "other", Category: "fare", Date: s.End, Yen: nil, Confidence: "unknown"})
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	v := FactIntent{Category: "bill", Date: s.End, Yen: yen(-17)}
	out, e := s.Suggest(v, "")
	if e != nil || len(out.Rows) != 2 || out.Rows[1].Candidate.Fact.ID != "c" || out.Rows[1].AmountDelta != nil {
		t.Fatal(out, e)
	}
	row := out.Rows[1].Candidate
	row.Select = true
	r, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{row}})
	if e != nil || r.ID == "" || r.After.Funding.Total != r.Before.Funding.Total+17 || r.Before.Unknown.MissingAmount != 3 || r.After.Unknown.MissingAmount != 2 || r.After.Unknown.Zero != 1 {
		t.Fatal(e, r.After.Funding, r.After.Unknown)
	}
	saved, e := b.Import(ConfirmImport{r.ID, s.Version, "fill-bill"})
	if e != nil || saved.Count != 1 {
		t.Fatal(e)
	}
	current := b.Snapshot()
	if len(current.Facts) != len(s.Facts) || !reflect.DeepEqual(current.Facts[3:], s.Facts[3:]) || *current.Facts[2].Yen != -17 {
		t.Fatal(current.Facts)
	}
	out, e = current.Suggest(v, "")
	if e != nil || len(out.Rows) != 1 || out.Rows[0].Status != "review" || !reflect.DeepEqual(out.Rows[0].Matches, []string{"c"}) {
		t.Fatal(out, e)
	}
}

func TestImportEarlierDeadlineSameTotal(t *testing.T) {
	s := fundingFixture()
	// 当初は翌期に必要だった追加手取りを当期中に用意する。
	s.Facts[0].Confidence = "unknown"
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	c := Candidate{Fact: s.Facts[1], Evidence: Evidence{Source: "見本"}, Select: true}
	c.Fact.Date = "2032-02-14"
	r, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{c}})
	if e != nil || r.ID == "" {
		t.Fatal(e)
	}
	if *r.Before.Funding != *r.After.Funding || r.After.Funding.Total != 15 || r.After.Funding.FirstDeadline != s.Start {
		t.Fatal(r.Before.Funding, r.After.Funding)
	}
	for i, old := range r.Before.Forecast.Days {
		next := r.After.Forecast.Days[i]
		want := int64(0)
		if old.Date >= c.Fact.Date && old.Date < s.Facts[1].Date {
			want = 5
		}
		if next.Cumulative-old.Cumulative != want || next.Date != old.Date {
			t.Fatal(old, next)
		}
	}
	if r.After.Forecast.Days[1].Additional != 5 || r.After.Forecast.Days[1].Cumulative != 15 {
		t.Fatal(r.After.Forecast.Days[1])
	}
	if !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("確認前に変更")
	}
	op := ConfirmImport{r.ID, s.Version, "advance"}
	saved, e := b.Import(op)
	if e != nil || !reflect.DeepEqual(saved.Current, r.After) {
		t.Fatal(e)
	}
	again, e := b.Import(op)
	if e != nil || !reflect.DeepEqual(saved, again) {
		t.Fatal(e)
	}
}
