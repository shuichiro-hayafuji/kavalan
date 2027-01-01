package consult

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestLedgerQuery(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{
		{"private-card", "s", "2032-02-14", "card", "card", "秘密", 11},
		{"private-atm", "s", "2032-02-14", "atm", "atm", "秘密", 3},
		{"private-charge", "s", "2032-02-13", "charge", "charge", "秘密", 4},
	}
	s.Facts = append(s.Facts, Fact{ID: "private-scheduled", Category: "秘密", Date: "2032-02-14", Yen: yen(30), Confidence: "confirmed"}, Fact{ID: "private-unknown", Category: "秘密", Date: "", Yen: yen(9876), Confidence: "unknown"})
	s.linked = map[string]string{"private-scheduled": "salary"}
	s.Budgets[1].Spent = 18
	before := clone(s)
	q := Query{"ledger_pair", s.Start, s.Start, ""}
	r, e := s.Select(q)
	want := []LedgerTotals{
		{Start: s.Start, End: "2032-02-14", Income: 30, IncomeCount: 1, PurchaseCount: 3, Purchases: 18, Net: 12, Partial: true},
		{Start: "2032-02-15", End: s.End, EstimatedCount: 1, Partial: true},
	}
	if e != nil || !reflect.DeepEqual(r.LedgerTotals, want) || r.End != s.End {
		t.Fatal(e, r)
	}
	b, e := s.Ledger()
	if e != nil || b.Periods[0].Net != 12 || b.Periods[1].Net != 0 || b.Periods[1].Cards.Earlier != 11 {
		t.Fatal(e, b.Periods)
	}
	raw, _ := json.Marshal(r)
	for _, label := range []string{"秘密", "private", "9876", "PaymentID", "給与", "salary", "card", "atm"} {
		if strings.Contains(string(raw), label) {
			t.Fatal(label, string(raw))
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("照会で変更")
	}
	q = Query{"ledger_range", "2032-02-14", "2032-02-15", ""}
	r, e = s.Select(q)
	if e != nil || len(r.LedgerTotals) != 2 || r.LedgerTotals[0].Net != 16 || r.LedgerTotals[0].PurchaseCount != 2 || r.LedgerTotals[1].Net != 0 {
		t.Fatal(e, r)
	}
	q.Kind = "ledger_period"
	if _, e = s.Select(q); e == nil {
		t.Fatal("期間照会の起点が複数")
	}
	q.Start = q.End
	q.Category = "secret"
	if _, e = s.Select(q); e == nil {
		t.Fatal("費目指定")
	}
	q.Category = ""
	q.Kind = "ledger_pair"
	r, e = s.Select(q)
	if e != nil || len(r.LedgerTotals) != 1 || !strings.Contains(selectionSource(q, r).Detail, "翌期は記録範囲外") {
		t.Fatal(e, r)
	}
	s.Purchases[0].Amount = math.MaxInt64
	if _, e = s.ledgerTotals(s.Start, s.End); e == nil {
		t.Fatal("購入合計のオーバーフロー")
	}
}

func TestLedgerAfterRebase(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-01-15", ForecastStart: "2032-02-10", AsOf: "2032-02-10T09:00:00+09:00", BalanceSource: "demo", End: "2032-03-14", Anchor: 15, Opening: 70,
		Facts:    []Fact{{ID: "pay", Category: "給与", Date: "2032-01-20", Yen: yen(90), Confidence: "confirmed"}},
		Evidence: map[string]Evidence{"pay": {Included: true}},
	}
	q := Query{"ledger_period", s.since(), s.since(), ""}
	r, e := s.Select(q)
	if e != nil || r.Start != "2032-01-15" || r.End != "2032-02-14" || len(r.LedgerTotals) != 1 || r.LedgerTotals[0].Partial || r.LedgerTotals[0].Net != 90 {
		t.Fatal(e, r)
	}
	q.Kind = "ledger_range"
	r, e = s.Select(q)
	if e != nil || len(r.LedgerTotals) != 1 || !r.LedgerTotals[0].Partial || r.LedgerTotals[0].IncomeCount != 0 {
		t.Fatal(e, r)
	}
}

func TestLedgerModelQueries(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{{"private-purchase", "s", "2032-02-14", "card", "card", "秘密", 11}}
	s.Budgets[1].Spent = 11
	calls := 0
	r, e := s.Discuss(t.Context(), "利用日基準の収支と翌期のカード引落を確認", func(_ context.Context, turn Turn) (string, error) {
		calls++
		for _, step := range turn.History {
			for _, private := range []string{"private-purchase", "秘密", "salary", "給与", "extra", "PaymentID"} {
				if strings.Contains(step.Result, private) {
					t.Fatal(private)
				}
			}
		}
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"ledger_period","Start":"2032-02-13","End":"2032-02-13"}}`, nil
		case 1:
			var first Selection
			if e := json.Unmarshal([]byte(turn.History[0].Result), &first); e != nil || len(first.LedgerTotals) != 1 || first.LedgerTotals[0].Net != 19 || first.End != "2032-02-14" {
				t.Fatal(e, first)
			}
			return `{"Query":{"Kind":"spending_period","Start":"2032-02-15","End":"2032-02-15"}}`, nil
		default:
			var second Selection
			if e := json.Unmarshal([]byte(turn.History[1].Result), &second); e != nil || len(second.Spending) != 1 || second.Spending[0].Earlier != 11 || second.Spending[0].Purchases != 0 {
				t.Fatal(e, second)
			}
			return `{"Answer":"登録分の差引は19円です。翌期のカード引落分は購入に重ねません。"}`, nil
		}
	})
	if e != nil || calls != 3 || len(r.Sources) != 2 || len(r.Proposals) != 0 || r.Sources[0].Scope != "2032-02-13〜2032-02-14" {
		t.Fatal(e, r)
	}
}

func TestRecordedLedgerCoverage(t *testing.T) {
	for _, tc := range []struct {
		income, purchase int
		want             string
	}{
		{0, 0, "確定入金と購入の登録なし"},
		{1, 0, "確定入金 1件 30円、購入の登録なし"},
		{0, 1, "確定入金の登録なし、購入 1件 30円、差引 -30円"},
		{1, 1, "確定入金 1件 30円、購入 1件 30円、差引 0円"},
	} {
		s := spendingBook(t).Snapshot()
		if tc.income == 0 {
			s.Facts[3].Confidence = "estimated"
		}
		if tc.purchase == 1 {
			s.Purchases = []Purchase{{"first", "s", "2032-02-14", "card", "card", "見本", 30}}
			s.Facts[0].Yen = yen(-30)
			s.Budgets[1].Spent = 30
		}
		book, err := s.Ledger()
		if err != nil {
			t.Fatal(err)
		}
		q := Query{"ledger_period", s.Start, s.Start, ""}
		result, err := s.Select(q)
		if err != nil || len(result.LedgerTotals) != 1 {
			t.Fatal(result, err)
		}
		row, total := book.Periods[0], result.LedgerTotals[0]
		if row.IncomeCount != tc.income || row.PurchaseCount != tc.purchase ||
			row.IncomeCount != total.IncomeCount || row.PurchaseCount != total.PurchaseCount ||
			row.Net != total.Net || row.Net != int64(30*(tc.income-tc.purchase)) {
			t.Fatal(row, total)
		}
		text := selectionSource(q, result).Detail
		if !strings.Contains(text, tc.want) || strings.Contains(text, "差引 ") != (tc.purchase == 1) || strings.Contains(text, "0件 0円") {
			t.Fatal(text)
		}
	}
}
