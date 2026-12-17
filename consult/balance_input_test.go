package consult

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestBalanceExplanation(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-05-14", Anchor: 15}
	for _, tc := range []struct {
		line, stamp string
		yen         int64
	}{
		{"２月２９日９時５分時点の口座残高は－１２，３４５円、取得元：銀行アプリ", "2032-02-29T09:05:00+09:00", -12345},
		{"2031/12/15 0:00 残高：0円\r\n根拠: 通帳", "2031-12-15T00:00:00+09:00", 0},
		{"2032-05-14T23:59 預金残高は4321円です。、取得元：残高照会", "2032-05-14T23:59:00+09:00", 4321},
	} {
		r, err := s.balanceCandidate(balanceInput{"v", tc.line})
		if err != nil || r.Candidate == nil || r.Candidate.AsOf != tc.stamp || *r.Candidate.Yen != tc.yen || r.Candidate.Source == "" || r.Question != "" {
			t.Error(tc, r, err)
		}
	}
	for _, line := range []string{"昨日", "2月30日9時5分", "5月15日10:30", "12月14日00:00", "1月1日24:00", "1月1日9:60", "1月1日", "1月1日9:15 UTC", "1月1日9:15 残高は10円と", "1月1日9:15 見込み"} {
		r, e := s.balanceCandidate(balanceInput{"v", line + " 残高は100円、取得元：銀行"})
		if e != nil || r.Candidate != nil || r.Question == "" {
			t.Error(line, r, e)
		}
	}
	for _, tail := range []string{"100円", "100円予定、取得元：銀行", "12,34円、取得元：銀行", "不明、取得元：銀行", "100円、取得元：A、取得元：B", "100円、取得元：銀行\n別の残高50円"} {
		r, _ := s.balanceCandidate(balanceInput{"v", "1月1日9:15 残高は" + tail})
		if r.Candidate != nil || r.Question == "" {
			t.Error(tail)
		}
	}
	s.End = "2033-05-14"
	if r, _ := s.balanceCandidate(balanceInput{"v", "1月1日9:15 残高は100円、取得元：銀行"}); r.Candidate != nil {
		t.Fatal("ambiguous year")
	}
}

func TestBalanceCandidateDoesNotRebase(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-05-14", Anchor: 15, Opening: 100, Facts: []Fact{{ID: "debit", Category: "交通", Date: "2032-03-27", Yen: yen(-70), Confidence: "confirmed"}}}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Error("候補の作成に書き込み権限は不要")
		}
		return b, nil
	}, nil)
	const route = "facts/balance-input"
	var d balanceDraft
	w := request(h, route, `{"Version":"v","Text":"3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ"}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Candidate == nil || d.Candidate.Source != "銀行アプリ" {
		t.Fatal(w.Code, w.Body)
	}
	if request(h, route, `{"Version":"old","Text":"test"}`).Code != 409 || request(h, route, `{"Version":"v","Text":"test","Status":{}}`).Code != 400 {
		t.Fatal("invalid input")
	}
	q := Rebase{Version: "v", Balance: *d.Candidate}
	if _, e := b.ReviewBasis(q); e == nil {
		t.Fatal("same day status required")
	}
	q.Status = map[string]string{"debit": "included"}
	rev, e := b.ReviewBasis(q)
	if e != nil || rev.After.Forecast.Days[0].Closing != 12345 {
		t.Fatal("included", e)
	}
	b.Discard(rev.ID)
	q.Status["debit"] = "pending"
	rev, e = b.ReviewBasis(q)
	if e != nil || rev.After.Forecast.Days[0].Closing != 12275 {
		t.Fatal("pending", e)
	}
	b.Discard(rev.ID)
	if !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("unexpected write")
	}
}
