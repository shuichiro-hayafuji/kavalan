package consult

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"

	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const cardHeader = "利用日,データ処理日,利用内容,金額,海外通貨利用金額,換算レート\n"

func TestMonthlyCardAPI(t *testing.T) {
	b, e := NewBook(fixture())
	if e != nil {
		t.Fatal(e)
	}
	s := b.Snapshot()
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if !write {
			t.Fatal("missing owner check")
		}
		return b, nil
	}, nil)
	call := func(q monthlyCardInput) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(q)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/facts/monthly/card", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, req)
		return w
	}
	dec := "2031/12/14,2031/12/15,見本動画,12,,\n"
	jan := "2032/1/14,2032/1/15,見本動画,12,,\n"
	raw1 := []byte(cardHeader + dec + "2031/12/14,2031/12/15,架空の返金元,-9,,\n")
	raw2 := []byte(cardHeader + dec + jan)
	q := monthlyCardInput{s.Version, "amex", "demo-card", [][]byte{raw1, raw2}}
	w := call(q)
	var r monthlyCardResult
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Excluded != 1 || r.Overlaps != 1 || len(r.Report.Candidates) != 1 || strings.Contains(w.Body.String(), "架空の返金元") {
		t.Fatal(w.Code, w.Body)
	}
	if len(r.Files) != 2 || r.Files[0].Inspected+r.Files[1].Inspected != r.Report.Inspected || r.Files[0].Omissions[0].Lines[0] != 3 || r.Files[1].Omissions[0].Reason != "ファイル1と重複" {
		t.Fatal(r.Files)
	}
	c := r.Report.Candidates[0]
	if c.Source != "demo-card" || len(c.History) != 2 || c.First != "2032-02-14" {
		t.Fatal(c)
	}
	if !reflect.DeepEqual(c.History[0].Origins, []statement.Location{{File: 1, Line: 2}, {File: 2, Line: 2}}) || !reflect.DeepEqual(c.History[1].Origins, []statement.Location{{File: 2, Line: 3}}) {
		t.Fatal(c.History)
	}
	plain, err := s.Monthly(MonthlyInput{s.Version, r.CSV})
	if err != nil || plain.Candidates[0].History[0].Origins != nil {
		t.Fatal(plain, err)
	}
	rev, e := b.ReviewMonthly(MonthlyReview{MonthlyInput: MonthlyInput{s.Version, r.CSV}, Choices: []MonthlyChoice{{Key: c.Key, Choice: "continue", Amount: 12, Category: "demo", First: c.First, PaymentDay: 15}}})
	if e != nil || rev.ID == "" || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal(e)
	}
	b.Discard(rev.ID)
	q.Files = append(q.Files, []byte(cardHeader+jan+jan))
	w = call(q)
	var a monthlyCardResult
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil || len(a.Report.NeedsReview) != 1 || len(a.Report.NeedsReview[0].History) != 3 || len(a.Report.Candidates) != 0 {
		t.Fatal(w.Code, w.Body)
	}
	history := a.Report.NeedsReview[0].History
	if !reflect.DeepEqual(history[1].Origins, []statement.Location{{File: 2, Line: 3}, {File: 3, Line: 2}}) || !reflect.DeepEqual(history[2].Origins, []statement.Location{{File: 3, Line: 3}}) {
		t.Fatal(history)
	}
	q.Version = "stale"
	if call(q).Code != 409 {
		t.Fatal("stale")
	}
	q.Version = s.Version
	for _, badFile := range [][]byte{nil, {0}, []byte("非公開のテスト文字列"), []byte(cardHeader + "2032/1/12,2032/1/13,非公開のテスト文字列,xxx,,")} {
		failed := call(monthlyCardInput{s.Version, "amex", "abc", [][]byte{raw1, badFile, raw2}})
		var problem CSVProblem
		if failed.Code != 422 || json.Unmarshal(failed.Body.Bytes(), &problem) != nil || !strings.HasPrefix(problem.Reason, "ファイル2　") || strings.Contains(failed.Body.String(), "非公開") || strings.Contains(failed.Body.String(), "見本動画") || strings.Contains(failed.Body.String(), "Report") || !reflect.DeepEqual(s, b.Snapshot()) {
			t.Fatal(failed.Code, failed.Body)
		}
	}
	for _, bad := range []monthlyCardInput{{s.Version, "amex", "bad alias", q.Files}, {s.Version, "myjcb", "abc", q.Files}, {s.Version, "amex", "abc", nil}, {s.Version, "amex", "abc", make([][]byte, 13)}, {s.Version, "amex", "abc", [][]byte{raw1, []byte("bad")}}} {
		if w := call(bad); w.Code != 422 || strings.Contains(w.Body.String(), "見本動画") {
			t.Fatal(w.Code, w.Body)
		}
	}
}
