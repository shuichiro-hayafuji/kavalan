package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestBalanceQuotes(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-05-14", Anchor: 15}
	const text = "銀行アプリで見た残高は－１２，３４５円でした。確認したのは2032年2月29日9時05分です。"
	x := balanceQuotes{"2032年2月29日", "9時05分", "－１２，３４５円", "銀行アプリ"}
	check := func(line string, v balanceQuotes, want bool) {
		t.Helper()
		raw, _ := json.Marshal(v)
		draft, e := s.quotedBalance(recurringInput{s.Version, line}, string(raw))
		if e != nil || want != (draft.Candidate != nil) || want != (draft.Question == "") {
			t.Errorf("line %s fields %+v result %+v", line, v, draft)
		}
		if want && (draft.Candidate == nil || draft.Candidate.AsOf != "2032-02-29T09:05:00+09:00" || *draft.Candidate.Yen != -12345 || draft.Candidate.Source != "銀行アプリ") {
			t.Fatal("wrong value")
		}
	}
	check(text, x, true)
	check("2032/2/29 9:05 に銀行アプリで確認。残高は-12,345円でした。", balanceQuotes{"2032/2/29", "9:05", "-12,345円", "銀行アプリ"}, true)
	for _, part := range []string{"他の口座", "郵便銀行も確認", "別アプリ", "ただし見込み", "午前", "午後", "推定", "別の口座は80円", "予定額", "未確認", "これは違いますか？", "合算", "1万円の入金前", "時刻はUTC", "追加の残高"} {
		check(text+part, x, false)
	}
	for _, v := range []balanceQuotes{
		{"2月29日", x.Time, x.Amount, x.Source}, {x.Date, "9時", x.Amount, x.Source}, {x.Date, x.Time, "１２，３４５円", x.Source},
		{x.Date, x.Time, "３４５円", x.Source}, {x.Date, x.Time, "-12,345円", x.Source}, {x.Date, x.Time, x.Amount, "通帳"}, {x.Date, x.Time, x.Amount, "見た"},
	} {
		check(text, v, false)
	}
	for _, raw := range []string{`{}`, `{"Save":true}`, `{"Date":5}`, `{} {}`} {
		draft, _ := s.quotedBalance(recurringInput{s.Version, text}, raw)
		if draft.Candidate != nil || draft.Question == "" {
			t.Fatal(raw)
		}
	}
}

func TestBalanceExtractionRequest(t *testing.T) {
	b, e := NewBook(Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 999})
	if e != nil {
		t.Fatal(e)
	}
	before := b.Snapshot()
	calls := 0
	const text = "3月27日10:20の銀行アプリの残高は0円"
	h := BalanceExtraction(b, func(_ context.Context, in []string) (string, error) {
		calls++
		if !reflect.DeepEqual(in, []string{text}) {
			t.Fatal("unexpected content")
		}
		return `{"Date":"3月27日","Time":"10:20","Amount":"0円","Source":"銀行アプリ"}`, nil
	})
	for _, tc := range []struct {
		version, text string
		status        int
	}{{"old", text, 409}, {"v", strings.Repeat("あ", 301), 422}, {"v", text, 200}} {
		raw, _ := json.Marshal(balanceInput{tc.version, tc.text})
		w := request(http.HandlerFunc(h), "facts/balance-extract", string(raw))
		if w.Code != tc.status || tc.status == 200 && !strings.Contains(w.Body.String(), `"Yen":0`) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 1 || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("unexpected send or mutation")
	}
	stale := BalanceExtraction(b, func(_ context.Context, _ []string) (string, error) {
		b.mu.Lock()
		b.state.Version = "next"
		b.mu.Unlock()
		return `{"Date":"3月27日","Time":"10:20","Amount":"0円","Source":"銀行アプリ"}`, nil
	})
	raw, _ := json.Marshal(balanceInput{"v", text})
	if w := request(stale, "facts/balance-extract", string(raw)); w.Code != 409 || w.Body.Len() != 0 {
		t.Fatal("stale suggestion", w.Code)
	}

}
