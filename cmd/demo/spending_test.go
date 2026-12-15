package main

import (
	"strings"
	"testing"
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
