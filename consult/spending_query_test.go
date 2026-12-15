package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSpendingQuery(t *testing.T) {
	s := spendingBook(t).Snapshot()
	s.Purchases = []Purchase{
		{"private-a", "s", "2032-02-14", "card", "card", "秘密の品名", 11},
		{"private-b", "f", "2032-02-13", "card", "card", "別の品名", 4},
		{"private-c", "s", "2032-02-14", "charge", "charge", "秘密の品名", 3},
	}
	s.Budgets[1].Spent = 14
	old := clone(s)
	q := Query{"spending", "2032-02-14", "2032-02-16", "social"}
	got, e := s.Select(q)
	want := []SpendingSummary{
		{Start: q.Start, End: q.Start, Category: q.Category, Purchases: 14, Count: 2, Used: 11, Later: 11},
		{Start: "2032-02-15", End: q.End, Category: q.Category, Due: 11, Earlier: 11, EstimatedDue: 11, DueCount: 1},
	}
	if e != nil || !reflect.DeepEqual(got.Spending, want) {
		t.Fatal(e, got.Spending)
	}
	r, e := s.Discuss(t.Context(), "比較", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"Query":{"Kind":"spending_period","Category":"social","Start":"2032-02-14","End":"2032-02-14"}}`, nil
		}
		data := turn.History[len(turn.History)-1].Result
		for _, raw := range []string{"private-", "品名", "請求", "給与", "PaymentID", "BudgetID", "2032-02-15", "charge"} {
			if strings.Contains(data, raw) {
				t.Fatal(raw, data)
			}
		}
		if len(turn.History) == 1 {
			if strings.Contains(data, "2032-02-16") {
				t.Fatal(data)
			}
			return `{"Query":{"Kind":"spending","Start":"2032-02-16","End":"2032-02-16"}}`, nil
		}
		return `{"Answer":"比較しました"}`, nil
	})
	if e != nil || len(r.Spending) != 2 || r.Spending[0].Start != "2032-02-13" || r.Spending[1].Due != 15 || r.Spending[1].DueCount != 2 || len(r.Proposals) > 0 || len(r.Sources) != 2 || !reflect.DeepEqual(s, old) {
		t.Fatal(e, r)
	}
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), "private-") || strings.Contains(string(data), "秘密の品名") {
		t.Fatal(string(data))
	}
	q.Kind = "spending_period"
	if _, e = s.Select(q); e == nil {
		t.Fatal("range was expanded")
	}
	q.Kind = "spending"
	q.Category = "未登録"
	missing, e := s.Select(q)
	if e != nil || missing.Spending[0].Count != 0 || missing.Spending[1].Due != 0 {
		t.Fatal(e, missing)
	}
}
