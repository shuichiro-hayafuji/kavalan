package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"strings"
	"testing"
)

func TestDemoEvidence(t *testing.T) {
	s := sample()
	b, e := consult.NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	n := int64(82000)
	actual := consult.Fact{ID: "csv/example", Category: "給与", Date: "2032-04-16", Yen: &n, Confidence: "confirmed"}
	preview, e := b.ReviewFacts(consult.Intake{Version: s.Version, Rows: []consult.Candidate{{Fact: actual, Evidence: consult.Evidence{Source: "bank/test"}, Select: true}}, Decisions: []consult.Decision{{CSV: actual.ID, Scheduled: "income1", Choice: "same"}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(consult.ConfirmImport{ID: preview.ID, Version: s.Version, OperationID: "test"}); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		question, detail string
		queries          int
	}{
		{"4月15日から4月16日までの給与の照合結果は？", "照会した2件のうち、残高計算に使うのは1件", 1},
		{"4月15日の給与は二重計上されている？", "照会範囲外", 1},
		{"4月16日の給与を照合して", "照会範囲外", 1},
		{"4月27日の固定費の照合結果を確認", "未照合", 1},
		{"4月16日から4月15日までの給与の照合結果は？", "日付と費目", 0},
		{"4月31日の給与の照合結果は？", "日付と費目", 0},
		{"照合を取り消して", "日付と費目", 0},
	} {
		r, e := b.Snapshot().Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Sources) != tc.queries || !strings.Contains(r.Text, tc.detail) || len(r.Proposals) != 0 {
			t.Fatal(tc, r, e)
		}
	}
}

func TestInvoiceQuestions(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		question, answer string
		queries          int
	}{
		{"4月18日のデモの請求の内訳は？", "見つかりません", 1},
		{"4月19日から4月18日までのデモの請求の内訳は？", "引落日と登録", 0},
		{"請求の内訳を教えて", "引落日と登録", 0},
		{"4月31日のデモの請求の内訳は？", "日付と費目", 0},
	} {
		r, e := s.Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Sources) != tc.queries || !strings.Contains(r.Text, tc.answer) || len(r.Proposals) != 0 {
			t.Fatal(tc, r, e)
		}
	}
}
