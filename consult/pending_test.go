package consult

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCompletePendingByID(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "other", Category: "salary", Date: "", Yen: yen(220), Confidence: "unknown"})
	s.Evidence = map[string]Evidence{"other": {Source: "見本"}}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("読み取りに更新権限を要求")
		}
		return b, nil
	}, nil)
	get := func(method, path string, code int) pendingFacts {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1/facts/pending"+path, nil))
		var p pendingFacts
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || (code == 200 && json.Unmarshal(w.Body.Bytes(), &p) != nil) {
			t.Fatal(w.Code)
		}
		return p
	}
	get("POST", "", 405)
	get("GET", "?category=salary", 400)
	p := get("GET", "", 200)
	if len(p.Rows) != 3 || p.Version != s.Version || p.Rows[0].Before.ID != "b" || p.Rows[1].Before.Yen != nil || p.Rows[2].Before.ID != "other" || p.Rows[2].Candidate.Evidence.Source != "見本" || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal(p)
	}
	rows := make([]Candidate, 0, 3)
	for _, r := range p.Rows {
		c := r.Candidate
		if c.Select || !reflect.DeepEqual(c.Fact, *r.Before) {
			t.Fatal(c)
		}
		c.Fact.Date = s.Start
		c.Fact.Confidence = "confirmed"
		c.Select = c.Fact.ID == "other"
		rows = append(rows, c)
	}
	in := Intake{Version: p.Version, Rows: rows}
	rev, e := b.ReviewFacts(in)
	if e != nil || rev.ID == "" || rev.After.Unknown.Income != 1 || rev.After.Funding.Total != 0 || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal(e, rev.ID)
	}
	key := ConfirmImport{rev.ID, rev.Version, "fill"}
	saved, e := b.Import(key)
	if e != nil || saved.Count != 1 {
		t.Fatal(saved.Count, e)
	}
	again, e := b.Import(key)
	if e != nil || !reflect.DeepEqual(saved, again) {
		t.Fatal(e)
	}
	if _, e = b.ReviewFacts(in); e != ErrStale {
		t.Fatal(e)
	}
	current := b.Snapshot()
	if len(current.Facts) != 4 || !reflect.DeepEqual(current.Facts[:3], s.Facts[:3]) || current.Facts[3].Date != s.Start || current.Facts[3].ID != "other" {
		t.Fatal(current.Facts)
	}
	if out := get("GET", "", 200); len(out.Rows) != 2 || out.Version != saved.Version {
		t.Fatal(out)
	}
}

func TestPendingScope(t *testing.T) {
	s := fixture()
	for _, id := range []string{"csv/x", "purchase/x", "series/x", "bill/x", "linked", "included"} {
		s.Facts = append(s.Facts, Fact{ID: id, Category: "見本", Date: s.Start, Yen: nil, Confidence: "unknown"})
	}
	s.linked = map[string]string{"linked": "other"}
	s.Evidence = map[string]Evidence{"included": {Included: true}}
	s.Facts = append(s.Facts, Fact{ID: "later", Category: "見本", Date: "2032-02-17", Yen: nil, Confidence: "unknown"})
	if p := s.pendingFacts(); len(p.Rows) != 2 || *s.pendingSummary() != (PendingSummary{MissingDate: 1, MissingAmount: 1}) {
		t.Fatal(p)
	}
}

func TestHomePending(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "both", Category: "未定", Date: "", Yen: nil, Confidence: "unknown"}, Fact{ID: "review", Category: "確認", Date: s.End, Yen: yen(50), Confidence: "unknown"}, Fact{ID: "out", Category: "期間外", Date: "2032-02-17", Yen: nil, Confidence: "unknown"}, Fact{ID: "csv/x", Category: "取込", Date: s.Start, Yen: nil, Confidence: "unknown"})
	overview, e := s.Cashflow()
	if e != nil || overview.Pending == nil || *overview.Pending != (PendingSummary{MissingDate: 1, MissingAmount: 1, MissingBoth: 1, Awaiting: 1}) || len(s.pendingFacts().Rows) != 4 || overview.Required.Days[3].Closing != 40 {
		t.Fatal(e, overview.Pending)
	}
	s.Facts = []Fact{s.Facts[0]}
	o, e := s.Cashflow()
	if e != nil || o.Pending != nil {
		t.Fatal(e, o.Pending)
	}
}

func TestCashPendingIdentity(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "other", Category: "salary", Date: s.End, Yen: nil, Confidence: "unknown"}, Fact{ID: "csv/row", Category: "salary", Date: s.End, Yen: nil, Confidence: "unknown"}, Fact{ID: "outside", Category: "salary", Date: "2032-02-17", Yen: nil, Confidence: "unknown"})
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	load := func(s Snapshot) map[string]string {
		t.Helper()
		o, e := s.Cashflow()
		if e != nil {
			t.Fatal(e)
		}
		ids := map[string]string{}
		for _, entry := range o.Entries {
			if entry.PendingID != "" {
				if entry.Budget || entry.Reason == "" {
					t.Fatal(entry)
				}
				ids[entry.PendingID] = entry.Date
			}
		}
		return ids
	}
	if got := load(s); !reflect.DeepEqual(got, map[string]string{"b": "", "c": s.End, "other": s.End}) {
		t.Fatal(got)
	}
	rows := s.pendingFacts().Rows
	c := rows[2].Candidate
	c.Select = true
	c.Fact.Yen = yen(18)
	c.Fact.Confidence = "estimated"
	rev, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{c}})
	if e != nil || rev.ID == "" || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal(e)
	}
	_, e = b.Import(ConfirmImport{rev.ID, s.Version, "confirm"})
	if e != nil {
		t.Fatal(e)
	}
	after := b.Snapshot()
	if !reflect.DeepEqual(load(after), map[string]string{"b": "", "c": s.End}) || len(after.Facts) != len(s.Facts) || !reflect.DeepEqual(after.Facts[1], s.Facts[1]) {
		t.Fatal(after.Facts)
	}
}

func TestAwaitingCash(t *testing.T) {
	s := fixture()
	s.AsOf = s.Start + "T10:00:00+09:00"
	s.BalanceSource = "試験"
	s.Facts = append(s.Facts,
		Fact{ID: "known", Category: "更新料", Date: s.End, Yen: yen(-50), Confidence: "unknown"},
		Fact{ID: "managed", Category: "反映済", Date: s.Start, Yen: yen(30), Confidence: "confirmed"},
		Fact{ID: "csv/charge", Category: "取込", Date: s.End, Yen: yen(-30), Confidence: "unknown"},
		Fact{ID: "later", Category: "期間外", Date: "2032-02-17", Yen: yen(15), Confidence: "unknown"},
		Fact{ID: "both", Category: "未定", Date: "", Yen: nil, Confidence: "unknown"})
	s.Evidence = map[string]Evidence{"managed": {Included: true, Source: "試験"}}
	o, e := s.Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	kinds := map[string]string{}
	for _, entry := range o.Entries {
		if entry.PendingKind != "" {
			if entry.Reason == "" || entry.Category == "取込" && entry.PendingID != "" {
				t.Fatal(entry)
			}
			kinds[entry.Category] = entry.PendingKind
		}
	}
	if !reflect.DeepEqual(kinds, map[string]string{"更新料": "awaiting", "取込": "awaiting", "salary": "date", "bill": "amount", "未定": "both"}) || o.Pending.Awaiting != 1 || o.Required.Days[3].Closing != 40 {
		t.Fatal(kinds, o.Pending)
	}
	// 基準残高への反映を維持する。
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	c := s.pendingFacts().Rows[2].Candidate
	c.Select = true
	c.Fact.Confidence = "estimated"
	included := c
	included.Fact.Date = s.Start
	included.Fact.Confidence = "confirmed"
	included.Evidence.Included = true
	check, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{included}})
	if e != nil || check.ID == "" || len(check.Rows) != 1 || check.Rows[0].NewlyCounted != nil || check.After.Forecast.Days[3].Closing != check.Before.Forecast.Days[3].Closing {
		t.Fatal(e, check.Rows)
	}
	rev, e := b.ReviewFacts(Intake{Version: s.Version, Rows: []Candidate{c}})
	if e != nil || rev.ID == "" || len(rev.Rows) != 1 || rev.Rows[0].AmountDelta == nil || *rev.Rows[0].AmountDelta != 0 || rev.Rows[0].NewlyCounted == nil || *rev.Rows[0].NewlyCounted != -50 || rev.After.Forecast.Days[3].Closing != rev.Before.Forecast.Days[3].Closing-50 || b.Snapshot().Version != s.Version {
		t.Fatal(e, rev.ID)
	}
	if _, e = b.Import(ConfirmImport{rev.ID, s.Version, "save"}); e != nil {
		t.Fatal(e)
	}
	after, e := b.Snapshot().Cashflow()
	if e != nil || after.Required.Days[3].Closing != -10 || after.Entries[3].PendingKind != "" || after.Entries[3].Reason != "" || after.Entries[2].PendingKind != "amount" {
		t.Fatal(e, after.Entries)
	}
}
