package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func evidenceFixture(t *testing.T) Snapshot {
	t.Helper()
	s := fixture()
	s.Facts = []Fact{
		{"salary", "給与", "2032-02-14", yen(321), "estimated"},
		{"csv/privateID", "振込先限定", "2032-02-15", yen(321), "confirmed"},
		{"fee", "固定費", "2032-02-13", yen(-10), "confirmed"},
		{"csv/fee", "振替", "2032-02-13", yen(-10), "confirmed"},
		{"pending", "未定", "", nil, "unknown"},
	}
	s.AsOf = "2032-02-13T09:00:00+09:00"
	s.BalanceSource = "privateSource"
	s.Evidence = map[string]Evidence{"csv/fee": {Source: "privateBank", Included: true}}
	p, e := s.reconcileRows([]Decision{{"csv/privateID", "salary", "same"}, {"csv/fee", "fee", "same"}}, map[string]bool{"salary": true, "fee": true})
	if e != nil || len(p) > 0 {
		t.Fatal(p, e)
	}
	return s
}

func TestScopedFactLinks(t *testing.T) {
	s := evidenceFixture(t)
	for _, tc := range []struct {
		start, end, category, hidden string
		want                         FactLink
	}{
		{"2032-02-14", "2032-02-15", "給与", "privateID", FactLink{"salary", ""}},
		{"2032-02-14", "2032-02-14", "", "振込先限定", FactLink{"salary", ""}},
		{"2032-02-15", "2032-02-15", "", "salary", FactLink{"", "csv/privateID"}},
		{"2032-02-14", "2032-02-15", "", "固定費", FactLink{"salary", "csv/privateID"}},
	} {
		q := Query{"facts", tc.start, tc.end, tc.category}
		r, e := s.Select(q)
		if e != nil || len(r.Links) != 1 || r.Links[0] != tc.want {
			t.Fatal(q, r, e)
		}
		data, _ := json.Marshal(r)
		if strings.Contains(string(data), tc.hidden) || strings.Contains(string(data), "privateBank") {
			t.Fatal("scope leak", string(data))
		}
		rows, e := s.evidenceRows(EvidenceRequest{s.Version, q})
		if e != nil || len(rows) != len(r.Facts) || rows[0].Outside != (tc.want.CSV == "" || tc.want.Scheduled == "") {
			t.Fatal(rows, e)
		}
	}
	for _, kind := range []string{"budgets", "estimated_income", "budget_refs"} {
		q := Query{kind, s.Start, s.Start, ""}
		r, e := s.Select(q)
		if e != nil || len(r.Links) > 0 || selectionSource(q, r).FactQuery != nil {
			t.Fatal(kind, r, e)
		}
	}
}

func TestFactEvidenceReadOnly(t *testing.T) {
	s := evidenceFixture(t)
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("read requested write access")
		}
		return b, nil
	}, nil)
	q := Query{"facts", s.Start, s.End, ""}
	fetch := func(v string, q Query, want int) []EvidenceRow {
		t.Helper()
		data, _ := json.Marshal(EvidenceRequest{v, q})
		w := request(h, "consult/evidence", string(data))
		var rows []EvidenceRow
		if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &rows) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, forbidden := range []string{"private", "salary", "csv/"} {
			if strings.Contains(w.Body.String(), forbidden) {
				t.Fatal(w.Body.String())
			}
		}
		return rows
	}
	rows := fetch(s.Version, q, 200)
	if len(rows) != 5 || rows[0].Group != 1 || rows[0].Reason != "CSVの入出金と照合済み" || rows[1].Group != 1 || rows[1].Reason != "" || rows[2].Group != 2 || rows[3].Reason != "基準残高に反映済み" || rows[4].Reason != "確認待ち" {
		t.Fatal(rows)
	}
	fetch("stale", q, 409)
	fetch(s.Version, Query{"policies", s.Start, s.Start, "social"}, 422)
	if b.Snapshot().Version != s.Version {
		t.Fatal("modified")
	}
}

func TestFactQueryEvidenceAfterFollowup(t *testing.T) {
	s := evidenceFixture(t)
	r, e := s.Discuss(t.Context(), "照合", func(_ context.Context, turn Turn) (string, error) {
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"facts","Start":"2032-02-14","End":"2032-02-14","Category":"給与"}}`, nil
		case 1:
			if strings.Contains(turn.History[0].Result, "privateID") || !strings.Contains(turn.History[0].Result, `"CSV":""`) {
				t.Fatal(turn.History)
			}
			return `{"Query":{"Kind":"facts","Start":"2032-02-14","End":"2032-02-15"}}`, nil
		default:
			if !strings.Contains(turn.History[1].Result, "csv/privateID") {
				t.Fatal(turn.History)
			}
			return `{"Answer":"確認しました"}`, nil
		}
	})
	if e != nil || len(r.Sources) != 2 || r.Sources[0].FactQuery.Category != "給与" || r.Sources[1].FactQuery.End != "2032-02-15" || !strings.Contains(r.Sources[0].Detail, "照会範囲外の組は1組") {
		t.Fatal(r, e)
	}
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), "321") || strings.Contains(string(data), "privateID") {
		t.Fatal("copied statement into reply")
	}
}
