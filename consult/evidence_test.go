package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func evidenceFixture(t *testing.T) Snapshot {
	t.Helper()
	s := fixture()
	s.Facts = []Fact{
		{ID: "salary", Category: "給与", Date: "2032-02-14", Yen: yen(321), Confidence: "estimated"},
		{ID: "csv/privateID", Category: "振込先限定", Date: "2032-02-15", Yen: yen(321), Confidence: "confirmed"},
		{ID: "fee", Category: "固定費", Date: "2032-02-13", Yen: yen(-10), Confidence: "confirmed"},
		{ID: "csv/fee", Category: "振替", Date: "2032-02-13", Yen: yen(-10), Confidence: "confirmed"},
		{ID: "pending", Category: "未定", Date: "", Yen: nil, Confidence: "unknown"},
	}
	s.AsOf = "2032-02-13T09:00:00+09:00"
	s.BalanceSource = "privateSource"
	s.Evidence = map[string]Evidence{"csv/fee": {Source: "privateBank", Included: true}}
	p, e := s.reconcileRows([]Decision{{CSV: "csv/privateID", Scheduled: "salary", Choice: "same"}, {CSV: "csv/fee", Scheduled: "fee", Choice: "same"}}, map[string]bool{"salary": true, "fee": true})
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
		rows, e := s.evidenceRows(EvidenceRequest{Version: s.Version, Query: q})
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
		data, _ := json.Marshal(EvidenceRequest{Version: v, Query: q})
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

func TestRoomExclusionEvidence(t *testing.T) {
	s := fundingFixture()
	q := RoomRequest{s.Version, "home"}
	base, err := s.SpendingLimit(q)
	if err != nil {
		t.Fatal(err)
	}
	s.Facts = append(s.Facts,
		Fact{ID: "private-a", Category: "見本入金", Date: "", Yen: yen(912345), Confidence: "unknown"},
		Fact{ID: "private-b", Category: "見本出金", Date: s.Start, Yen: yen(-912346), Confidence: "unknown"},
		Fact{ID: "private-c", Category: "見本不明", Date: s.End, Yen: nil, Confidence: "unknown"},
		Fact{ID: "private-d", Category: "見本ゼロ", Date: "", Yen: yen(0), Confidence: "unknown"},
		Fact{ID: "old", Category: "対象外", Date: "2032-02-12", Yen: yen(-3), Confidence: "unknown"},
		Fact{ID: "future", Category: "対象外", Date: "2032-03-18", Yen: yen(-3), Confidence: "unknown"},
	)
	s.Evidence = map[string]Evidence{"private-a": {Source: "secret-source"}}
	r, err := s.SpendingLimit(q)
	if err != nil || r.UnknownFacts != 4 || r.Unknown != (RoomUnknown{Income: 1, Debit: 1, MissingAmount: 1, Zero: 1, Undated: 2}) {
		t.Fatal(err, r)
	}
	r.UnknownFacts = 0
	r.Unknown = RoomUnknown{}
	if !reflect.DeepEqual(base, r) {
		t.Fatal("未確認の明細で上限または見込み入金の除外結果が変わりました")
	}
	_, err = s.Discuss(t.Context(), "上限", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"Room":{"Version":"v","BudgetID":"home"}}`, nil
		}
		result := turn.History[0].Result
		if !strings.Contains(result, `"MissingAmount":1`) || strings.Contains(result, "見本") || strings.Contains(result, "private") || strings.Contains(result, "91234") {
			t.Fatal(result)
		}
		return `{"Answer":"確認しました。"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("書込権限を要求")
		}
		return b, nil
	}, nil)
	query := Query{Kind: "room_unknown"}
	fetch := func(version string, q Query, want int) []EvidenceRow {
		body, _ := json.Marshal(EvidenceRequest{Version: version, Query: q})
		w := request(h, "consult/evidence", string(body))
		var rows []EvidenceRow
		if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &rows) != nil || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "secret-source") {
			t.Fatal(w.Code, w.Body.String())
		}
		return rows
	}
	rows := fetch(s.Version, query, 200)
	if len(rows) != 4 || rows[0].Role != "入金" || rows[1].Role != "出金" || *rows[1].Yen != -912346 || rows[2].Yen != nil || *rows[3].Yen != 0 {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if row.Reason != "確認待ち" || row.Confidence != "unknown" {
			t.Fatal(row)
		}
	}
	fetch("old", query, 409)
	for _, req := range []EvidenceRequest{
		{Version: s.Version, Query: query, PendingScope: &CardMonth{"demo", "2032-02"}},
		{Version: s.Version, Query: query, SeparatePendingCards: true, PendingScope: &CardMonth{"demo", "2032-01"}},
		{Version: s.Version, Query: Query{Kind: "facts", Start: s.Start, End: s.End}, SeparatePendingCards: true},
	} {
		data, _ := json.Marshal(req)
		if got := request(h, "consult/evidence", string(data)); got.Code != 422 {
			t.Fatal(got.Code)
		}
	}
	fetch(s.Version, Query{Kind: "room_unknown", Category: "給与"}, 422)
	if _, e := s.Select(Query{Kind: "room_unknown", Start: s.Start, End: s.End}); e == nil {
		t.Fatal("モデルの照会に本人用内訳を許可")
	}
}

func TestPendingEvidenceKeys(t *testing.T) {
	s := fundingFixture()
	for _, id := range []string{"private-a", "private-b", "csv/private-c", "series/private-d"} {
		s.Facts = append(s.Facts, Fact{ID: id, Category: "同じ予定", Date: s.Start, Yen: yen(-1), Confidence: "unknown"})
	}
	p := s.pendingFacts()
	if len(p.Rows) != 2 {
		t.Fatal(p)
	}
	keys := map[string]string{}
	for _, row := range p.Rows {
		if row.Candidate.Select || row.PendingKey == "" || keys[row.PendingKey] != "" || row.Before.ID != row.Candidate.Fact.ID {
			t.Fatal(row)
		}
		keys[row.PendingKey] = row.Before.ID
	}
	for _, q := range []Query{{Kind: "room_unknown"}, {Kind: "facts", Start: s.Start, End: s.End, Category: "同じ予定"}} {
		rows, err := s.evidenceRows(EvidenceRequest{Version: s.Version, Query: q})
		if err != nil || len(rows) != 4 {
			t.Fatal(err, rows)
		}
		data, _ := json.Marshal(rows)
		if strings.Contains(string(data), "private") {
			t.Fatal("内訳に元のIDが含まれています")
		}
		if keys[rows[0].PendingKey] != "private-a" || keys[rows[1].PendingKey] != "private-b" || rows[2].PendingKey != "" || rows[3].PendingKey != "" {
			t.Fatal(rows)
		}
	}
	s.Version = "another"
	for _, r := range s.pendingFacts().Rows {
		if keys[r.PendingKey] != "" {
			t.Fatal("版をまたいで同じキーが使われました")
		}
	}
}
