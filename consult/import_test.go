package consult

import (
	"errors"
	"reflect"
	"testing"
)

func testBook(t *testing.T) *Book {
	t.Helper()
	b, err := NewBook(fixture())
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func batch() Intake {
	return Intake{Version: "v1", Balance: &Balance{"2032-02-13T12:00:00+09:00", yen(40), "残高確認"}, Rows: []Candidate{
		{Fact: fixture().Facts[0], Evidence: Evidence{Source: "口座履歴", Included: true}, Select: true},
		{Fact: Fact{ID: "d", Category: "transport", Date: "2032-02-15", Yen: yen(-10), Confidence: "estimated"}, Evidence: Evidence{Source: "本人の説明"}, Select: true},
		{Fact: Fact{ID: "e", Category: "extra", Date: "2032-02-16", Yen: yen(100), Confidence: "confirmed"}, Evidence: Evidence{Source: "明細"}},
	}}
}
func TestReviewImportAndRepeat(t *testing.T) {
	b := testBook(t)
	in := batch()
	r, err := b.ReviewFacts(in)
	if err != nil || r.ID == "" || r.Rows[0].Status != "updated" || r.Rows[1].Status != "new" || r.After.Forecast.Days[3].Closing != -25 || r.After.Forecast.Excluded["fact/a"] != "基準残高に反映済み" {
		t.Fatal(r, err)
	}
	if !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal("確認前に登録")
	}
	*in.Rows[1].Fact.Yen = 500
	*r.AfterBalance.Yen = 1000
	*r.Rows[0].Before.Yen = 300
	c := ConfirmImport{r.ID, r.Version, "request"}
	saved, err := b.Import(c)
	s := b.Snapshot()
	if err != nil || saved.Count != 2 || s.Opening != 40 || len(s.Facts) != 4 || *s.Facts[3].Yen != -10 || !reflect.DeepEqual(s.Budgets, fixture().Budgets) {
		t.Fatal(saved, s, err)
	}
	again, err := b.Import(c)
	if err != nil || !reflect.DeepEqual(saved, again) {
		t.Fatal(again, err)
	}
	in = batch()
	in.Version = s.Version
	r, err = b.ReviewFacts(in)
	if err != nil || r.ID != "" || r.Rows[1].Status != "registered" || r.Rows[0].Status != "registered" {
		t.Fatal(r, err)
	}
	c.ID = "different"
	if _, err = b.Import(c); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestAmbiguityCancelAndEdit(t *testing.T) {
	b := testBook(t)
	in := batch()
	in.Rows[1].Fact.Date = in.Rows[0].Fact.Date
	in.Rows[1].Fact.Yen = yen(-60)
	r, err := b.ReviewFacts(in)
	if err != nil || r.ID != "" || r.Rows[1].Status != "review" || !reflect.DeepEqual(r.Rows[1].Matches, []string{"a"}) {
		t.Fatal(r, err)
	}
	in.Rows[1].Distinct = true
	r, err = b.ReviewFacts(in)
	if err != nil || r.ID == "" {
		t.Fatal(err)
	}
	b.Discard(r.ID)
	if _, err = b.Import(ConfirmImport{r.ID, r.Version, "cancelled"}); !errors.Is(err, ErrCandidate) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal("破棄した案が反映されました")
	}
	in = batch()
	in.Balance = nil
	in.Rows = in.Rows[:1]
	in.Rows[0].Evidence.Included = false
	in.Rows[0].Fact.Date = "2032-02-16"
	r, err = b.ReviewFacts(in)
	if err != nil || r.Rows[0].Before.Date != "2032-02-13" || r.After.Forecast.Days[0].Closing != 92 || r.After.Forecast.Days[3].Closing != -15 {
		t.Fatal(r, err)
	}
}

func TestBadBasisAndConflict(t *testing.T) {
	b := testBook(t)
	for _, f := range []func(*Intake){
		func(in *Intake) { in.Balance.AsOf = "2032-02-13T17:00:00Z" },
		func(in *Intake) { in.Rows[0].Fact.Date = "2032-02-14" },
		func(in *Intake) { in.Rows[0].Fact.Confidence = "estimated" },
		func(in *Intake) { in.Rows[1].Fact.ID = "a" },
		func(in *Intake) { in.Balance.Yen = nil },
	} {
		in := batch()
		f(&in)
		if _, err := b.ReviewFacts(in); !errors.Is(err, ErrCandidate) {
			t.Fatal(err)
		}
	}
	one, _ := b.ReviewFacts(batch())
	two, _ := b.ReviewFacts(batch())
	if _, err := b.Import(ConfirmImport{one.ID, "v1", "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Import(ConfirmImport{two.ID, "v1", "b"}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}

func TestImportInvalidatesBudget(t *testing.T) {
	b, _, choice := appFixture(t)
	review, err := b.ReviewFacts(batch())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{review.ID, "v1", "import"}); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Adopt(choice); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}

func TestImportUnknownToConfirmed(t *testing.T) {
	backup := privateDir(t)
	b, err := OpenLocalBook(privateDir(t), backup, fixture())
	if err != nil {
		t.Fatal(err)
	}
	review := func(version string, fact Fact) Review {
		t.Helper()
		r, e := b.ReviewFacts(Intake{Version: version, Rows: []Candidate{
			{Fact: fact, Evidence: Evidence{Source: "見本"}, Select: true},
			{Fact: Fact{ID: "unused", Category: "保留", Date: "", Yen: nil, Confidence: "unknown"}, Evidence: Evidence{Source: "見本"}},
		}})
		if e != nil || r.ID == "" {
			t.Fatal(e)
		}
		return r
	}
	r := review("v1", Fact{ID: "c", Category: "bill", Date: "2032-02-16", Yen: yen(-17), Confidence: "unknown"})
	if r.Before.Unknown == nil || *r.Before.Unknown != (RoomUnknown{Income: 1, MissingAmount: 1, Undated: 1}) || r.After.Unknown == nil || *r.After.Unknown != (RoomUnknown{Income: 1, Debit: 1, Undated: 1}) || *r.Before.Funding != *r.After.Funding || !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal(r.Before.Unknown, r.After.Unknown)
	}
	c := ConfirmImport{r.ID, r.Version, "pending"}
	saved, err := b.Import(c)
	if err != nil || saved.Count != 1 || !reflect.DeepEqual(saved.Current, r.After) {
		t.Fatal(err)
	}
	next := review(saved.Version, Fact{ID: "c", Category: "bill", Date: "2032-02-16", Yen: yen(-17), Confidence: "confirmed"})
	if !reflect.DeepEqual(next.Before, saved.Current) || next.After.Unknown == nil || *next.After.Unknown != (RoomUnknown{Income: 1, Undated: 1}) || next.After.Funding.Total != saved.Current.Funding.Total+17 {
		t.Fatal(next.After.Unknown, next.After.Funding)
	}
	confirmed, err := b.Import(ConfirmImport{next.ID, next.Version, "confirmed"})
	if err != nil || !reflect.DeepEqual(confirmed.Current, next.After) {
		t.Fatal(err)
	}
	restored := openTest(t, privateDir(t), backup)
	again, err := restored.Import(c)
	if err != nil || !reflect.DeepEqual(again, saved) {
		t.Fatal(err)
	}
	if n, u := restored.Snapshot().unknownCounts(); n != 1 || u != *confirmed.Current.Unknown {
		t.Fatal(n, u)
	}
}

func TestCountingTransitions(t *testing.T) {
	for _, tc := range []struct {
		name, date, confidence, reason string
		old                            int64
		amount                         *int64
	}{
		{"income", "2032-02-14", "unknown", "確認待ち", 80, yen(82)},
		{"expense", "", "unknown", "日付未確認", -60, yen(-60)},
		{"missing", "2032-02-13", "unknown", "金額未確認", -60, nil},
		{"later", "2032-02-17", "estimated", "期間外", -60, yen(-75)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture()
			s.Facts[0].Yen = yen(tc.old)
			b, e := NewBook(s)
			if e != nil {
				t.Fatal(e)
			}
			c := Candidate{Fact: Fact{ID: "a", Category: "rent", Date: tc.date, Yen: tc.amount, Confidence: tc.confidence}, Evidence: Evidence{Source: "試験"}, Select: true}
			in := Intake{Version: s.Version, Rows: []Candidate{c}}
			r, e := b.ReviewFacts(in)
			if e != nil || r.ID == "" || len(r.Rows) != 1 {
				t.Fatal(e, r.Rows)
			}
			row := r.Rows[0]
			if row.RemovalReason != tc.reason || row.RemovalImpact == nil || *row.RemovalImpact != -tc.old || row.NewlyCounted != nil || r.After.Forecast.Days[3].Closing-r.Before.Forecast.Days[3].Closing != -tc.old {
				t.Fatal(row)
			}
			if _, e = b.Import(ConfirmImport{r.ID, s.Version, "remove"}); e != nil {
				t.Fatal(e)
			}
			in.Version = b.Snapshot().Version
			in.Rows[0].Fact = s.Facts[0]
			rev, e := b.ReviewFacts(in)
			if e != nil || rev.ID == "" || len(rev.Rows) != 1 || rev.Rows[0].RemovalImpact != nil || rev.Rows[0].NewlyCounted == nil || *rev.Rows[0].NewlyCounted != tc.old || rev.After.Forecast.Days[3].Closing != r.Before.Forecast.Days[3].Closing {
				t.Fatal(e, rev.Rows)
			}
		})
	}
	r, e := testBook(t).ReviewFacts(batch())
	if e != nil || r.Rows[0].RemovalImpact == nil || *r.Rows[0].RemovalImpact != 60 || r.Rows[0].RemovalReason != "基準残高に反映済み" || r.After.Forecast.Days[3].Closing-r.Before.Forecast.Days[3].Closing == 60 {
		t.Fatal(e, r.Rows)
	}
}
