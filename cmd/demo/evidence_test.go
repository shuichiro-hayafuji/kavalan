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

func TestInvoiceComparisonQuestions(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	save := func(id string, bills ...consult.Bill) {
		t.Helper()
		r, e := b.ReviewSchedule(consult.ScheduleInput{Version: b.Snapshot().Version, Bills: bills})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = b.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: id}); e != nil {
			t.Fatal(e)
		}
	}
	a := consult.Bill{Card: "デモ", Payment: "2032-04-18", Amount: 72}
	save("first", a, consult.Bill{Card: "デモ", Payment: "2032-05-18", Amount: 40})
	a.Amount = 64
	a.Confirmed = true
	save("second", a)
	s := b.Snapshot()
	for _, tc := range []struct {
		question, detail string
		calls            int
	}{
		{"4月から5月までのデモの請求の前回比は？", "前回比 -8円", 1},
		{"2032年5月のデモの請求額の前月比は？", "前月比 -24円", 1},
		{"5月のデモの請求の前回比は？", "初回登録", 1},
		{"4月のデモの請求の前月比は？", "前月の請求なし", 1},
		{"3月のデモの請求の前月比は？", "予測期間外", 0},
		{"4月のデモの請求の前回比と前月比は？", "比較の基準", 0},
		{"5月から4月までのデモの請求の前回比は？", "引落年月", 0},
	} {
		r, e := s.Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Sources) != tc.calls || !strings.Contains(r.Text, tc.detail) || len(r.Proposals) != 0 || tc.calls == 1 && r.Sources[0].Detail != r.Text {
			t.Fatal(tc, e, r.Text, r.Sources)
		}
	}
}

func TestBalanceDateQuestions(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		q, yes, no string
		n          int
	}{
		{"月末と家計期間末と給料日前日の残高を比較して", "給料日 2032-04-15（見込み）", "2032-09-30", 3},
		{"4月1日から4月30日までの月末の残高は？", "2032-04-30", "2032-03-31", 1},
		{"家計期間末の残高は？", "2032-04-14", "2032-03-31", 1},
		{"4月14日から4月14日までの給料日前日の残高は？", "両方", "2032-04-15", 1},
		{"4月15日から4月14日までの月末の残高は？", "開始日", "予算込み", 0},
	} {
		r, e := s.Discuss(t.Context(), tc.q, simulate)
		if e != nil || len(r.Sources) != tc.n || !strings.Contains(r.Text, tc.yes) || strings.Contains(r.Text, tc.no) || len(r.Proposals) != 0 {
			t.Fatal(tc, e, r.Text)
		}
	}
}

func TestLedgerQuestions(t *testing.T) {
	s := sample()
	s.Budgets[1].Spent = 27
	paid := int64(-27)
	s.Facts = append(s.Facts, consult.Fact{ID: "purchase/private", Date: "2032-04-14", Category: "日用品", Yen: &paid, Confidence: "confirmed"})
	s.Purchases = []consult.Purchase{{ID: "private", BudgetID: "home", Use: "2032-04-14", Method: "debit", PaymentID: "purchase/private", Label: "非公開", Amount: 27}}
	for _, tc := range []struct {
		q, yes, no string
		n          int
	}{
		{"今月と翌月の月間収支を比較して", "見込み入金1件は除外", "2032-05-15", 1},
		{"今月の収支は？", "差引 -27円", "2032-04-15", 1},
		{"月間収支は？", "2032-09-14", "非公開", 1},
		{"4月15日から5月1日までの収支は？", "期間の一部", "-27円", 1},
		{"4月15日から4月14日までの収支は？", "開始日", "差引", 0},
	} {
		r, e := s.Discuss(t.Context(), tc.q, simulate)
		if e != nil || len(r.Sources) != tc.n || !strings.Contains(r.Text, tc.yes) || strings.Contains(r.Text, tc.no) || len(r.Proposals) != 0 || tc.n > 0 && r.Sources[0].Detail != r.Text {
			t.Fatal(tc, e, r.Text)
		}
	}
}

func TestPeriodCashQuestions(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		question, want, omit string
		n                    int
	}{
		{"期間別の不足日を教えて", "初回は2032-04-10に800円", "72900円", 1},
		{"4月15日から4月15日までの期間別の不足額は？", "出金が先なら不足は2032-04-15に36537円", "日末の不足は", 1},
		{"期間別の資金繰りを見せて", "予算込み 72900円 → -5200円", "固定費", 1},
		{"4月14日から4月15日までの家計期間別の収支は？", "入金 81000円（うち見込み 81000円）", "2032-04-16", 1},
		{"4月15日から4月14日までの資金繰りの内訳は？", "開始日", "予算込み", 0},
	} {
		r, e := s.Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Sources) != tc.n || len(r.Proposals) != 0 || !strings.Contains(r.Text, tc.want) || strings.Contains(r.Text, tc.omit) {
			t.Fatal(tc, e, r.Text)
		}
		if tc.question == "期間別の不足日を教えて" && (!strings.Contains(r.Sources[0].Detail, "72900円") || !strings.Contains(r.Text, "未確認の入出金")) {
			t.Fatal(r)
		}
		if tc.n > 0 && r.Sources[0].Title != "期間別の資金繰り" {
			t.Fatal(r.Sources)
		}
	}
}

func TestBalanceWarningComparison(t *testing.T) {
	r, err := sample().Discuss(t.Context(), "月末と給料日前日の残高を比較して", simulate)
	if err != nil || len(r.Sources) != 2 || len(r.Proposals) != 0 {
		t.Fatal(err, r.Sources)
	}
	for i, want := range []string{"見込み出金5件", "見込み出金4件"} {
		detail := r.Sources[i].Detail
		if !strings.Contains(detail, want) || !strings.Contains(detail, "暫定の残高です（入金1件）。うち日付未定1件。") || !strings.Contains(r.Text, detail) || strings.Contains(detail, "支払いが確定すると") {
			t.Fatal(detail)
		}
	}
}

func TestBalanceExpenseQuestion(t *testing.T) {
	s := sample()
	n := int64(-700)
	s.Facts = append(s.Facts, consult.Fact{ID: "early", Category: "期限当日", Date: "2032-04-14", Yen: &n, Confidence: "unknown"}, consult.Fact{ID: "late", Category: "期限後", Date: "2032-04-15", Yen: &n, Confidence: "unknown"})
	r, err := s.Discuss(t.Context(), "4月14日までに未確認の出金も含めると副業はいくら必要？", simulate)
	if err != nil || len(r.Funding) != 1 || r.Funding[0].PendingCount != 1 || r.Funding[0].Proposed.Total != 5900 || len(r.Sources) != 2 || !strings.Contains(r.Text, "5900円") || !strings.Contains(r.Text, "見込み入金") || len(r.Proposals) != 0 {
		t.Fatal(err, r.Text)
	}
	bad, err := s.Discuss(t.Context(), "2月31日までの確認待ちの支出を含めると手取りはいくら必要？", simulate)
	if err != nil || len(bad.Funding) > 0 || !strings.Contains(bad.Text, "期限を") {
		t.Fatal(err, bad.Text)
	}
}
