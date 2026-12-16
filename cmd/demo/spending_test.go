package main

import (
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestSpendingSummary(t *testing.T) {
	for _, q := range []string{"今月と翌月の購入実績とカード引落を比べて", "今月と翌月の日用品のカード利用と引落は？", "4月14日から4月15日までの食費の購入実績とカード引落は？"} {
		r, e := sample().Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Spending) != 2 || !strings.Contains(r.Text, "該当記録はありません") || r.Spending[0].End != "2032-04-14" || r.Spending[1].Start != "2032-04-15" {
			t.Fatal(q, e, r)
		}
		if strings.Contains(q, "食費") && (r.Spending[0].Category != "食費" || r.Spending[0].Start != "2032-04-14" || r.Spending[1].End != "2032-04-15") {
			t.Fatal(r)
		}
	}
}

func mixedSpendingSample(s *consult.Snapshot) {
	for _, v := range []struct {
		id, date string
		n        int64
	}{{"charge", "2032-03-18", -1000}, {"atm", "2032-03-19", -500}, {"card", "2032-04-18", -600}} {
		s.Facts = append(s.Facts, consult.Fact{ID: v.id, Category: v.id, Date: v.date, Yen: &v.n, Confidence: "confirmed"})
	}
	s.Budgets[0].Spent = 1300
	s.Budgets[1].Spent = 200
	for _, v := range []struct {
		id, budget, method string
		n                  int64
	}{{"p1", "food", "charge", 400}, {"p2", "home", "charge", 200}, {"p3", "food", "atm", 300}, {"p4", "food", "card", 600}} {
		s.Purchases = append(s.Purchases, consult.Purchase{ID: v.id, BudgetID: v.budget, Use: "2032-03-20", Method: v.method, PaymentID: v.method, Label: "見本", Amount: v.n})
	}
}

func TestPaymentMixChat(t *testing.T) {
	s := sample()
	mixedSpendingSample(&s)
	if _, e := consult.NewBook(s); e != nil {
		t.Fatal(e)
	}
	r, e := s.Discuss(t.Context(), "今月の購入実績と資金移動を比べて", simulate)
	if e != nil || len(r.Spending) != 1 || !strings.Contains(r.Text, "資金移動1500円") {
		t.Fatal(e, r)
	}
	row := r.Spending[0]
	if row.Purchases != 1500 || row.Later != 600 || row.Mix.Transfers.Count != 2 {
		t.Fatal(row)
	}
	r, e = s.Discuss(t.Context(), "今月の交際費の支払方法別の購入実績は？", simulate)
	if e != nil || !strings.Contains(r.Text, "残りは21700円") {
		t.Fatal(e, r)
	}
}

func pairSpendingSample(s *consult.Snapshot) {
	mixedSpendingSample(s)
	s.Purchases = append(s.Purchases, consult.Purchase{ID: "next", BudgetID: "food1", Use: "2032-04-15", Method: "charge", PaymentID: "charge", Label: "見本", Amount: 350})
	s.Budgets[3].Spent = 350
}

func TestPaymentMixPairChat(t *testing.T) {
	s := sample()
	pairSpendingSample(&s)
	if _, e := consult.NewBook(s); e != nil {
		t.Fatal(e)
	}
	r, e := s.Discuss(t.Context(), "今月と翌月の購入実績と資金移動を比べて", simulate)
	if e != nil || len(r.Spending) != 2 || len(r.Sources) != 1 || !strings.Contains(r.Text, "350円は期間前") || strings.Contains(r.Text, "対象外") {
		t.Fatal(e, r)
	}
	a, b := r.Spending[0], r.Spending[1]
	if !strings.Contains(r.Text, "チャージのうち照会範囲内の購入は950円、差額は50円") || !strings.Contains(r.Text, "ATM出金のうち照会範囲内の購入は300円、差額は200円") || a.Mix.Transfers.Later != 350 || b.Mix.Prior != 350 || b.Mix.Transfers != nil || b.Due != 600 {
		t.Fatal(a, b)
	}
}
