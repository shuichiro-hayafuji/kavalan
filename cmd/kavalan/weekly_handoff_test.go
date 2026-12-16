//go:build postgreschecks

package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
)

func checkWeeklyHandoff(t *testing.T, send func(string, string, int) string, plan *fixturePlan, route *string, ios func()) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	decode := func(raw string, v any) {
		t.Helper()
		if e := json.Unmarshal([]byte(raw), v); e != nil {
			t.Fatal(e)
		}
	}
	const date = "2032-02-13"
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	plan.answer = func(turn consult.Turn) string {
		if len(turn.History) > 0 {
			return `{"Answer":"試算です。"}`
		}
		return `{"NewBudgetPreview":{"Version":"` + turn.Version + `","Rows":[{"Category":"食費","Start":"2032-02-13","Mode":"daily","Yen":50}]}}`
	}
	defer func() { plan.answer = nil }()
	var reply consult.Reply
	decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": "今期の食費を試算"}), 200), &reply)
	if len(reply.Proposals) != 1 {
		t.Fatal(reply.Text)
	}
	*route = ""
	choice := consult.Choice{ThreadID: thread.ThreadID, Version: reply.Version, Revision: reply.Revision, OperationID: "weekly-budget", Number: 1}
	var adopted consult.Adoption
	decode(send("confirm", encode(choice), 200), &adopted)
	var ledger consult.Ledger
	decode(send("purchases", "", 200), &ledger)
	var id string
	for _, b := range ledger.Budgets {
		if b.Start == date && b.Category == "食費" {
			id = b.ID
		}
	}
	if id == "" || ledger.Version != adopted.Version {
		t.Fatal("予算未反映")
	}
	buy := consult.Purchase{ID: "snack", BudgetID: id, Use: date, Method: "card", PaymentID: "purchase/snack", Label: "軽食", Amount: 12}
	in := consult.Intake{Version: ledger.Version, Purchase: &consult.PurchaseChange{Purchase: buy, PaymentDate: "2032-02-16"}}
	var review consult.Review
	decode(send("facts/review", encode(in), 200), &review)
	send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "weekly-purchase"}), 200)
	read := func(day, detail string) weekly.View {
		t.Helper()
		var v weekly.View
		decode(send("week/review", encode(map[string]string{"Date": day, "Detail": detail}), 200), &v)
		return v
	}
	initial := read(date, "")
	if initial.Start != "2032-02-09" || initial.End != "2032-02-15" || initial.Reflection != "second" || initial.Planned != 1 || initial.Missed != 0 || initial.Count != 1 || initial.Spent != 12 || initial.MealDays != 1 || initial.Kcal != 160 || initial.Weights != 1 || initial.Average != 53200 {
		t.Fatal(initial)
	}
	if len(initial.Plans)+len(initial.Uses)+len(initial.Budgets)+len(initial.Measurements)+len(initial.Meals) != 0 {
		t.Fatal("内訳の混入")
	}
	check := func() {
		for _, detail := range []string{"plans", "meals", "weight", "budget"} {
			v := read(initial.End, detail)
			counts := map[string]int{"plans": len(v.Plans), "meals": len(v.Meals), "weight": len(v.Measurements), "budget": len(v.Uses)}
			for kind, n := range counts {
				want := 0
				if detail == kind {
					want = 1
					if kind == "meals" || kind == "weight" {
						want = 7
					}
				}
				if n != want {
					t.Fatal(detail, kind, n, want)
				}
			}
			if len(v.Budgets) != counts["budget"] {
				t.Fatal(detail, v.Budgets)
			}
			if detail == "budget" && (v.Budgets[0].Remaining != 38 || v.Budgets[0].WeekSpent != 12 || v.Uses[0].Date != date) {
				t.Fatal(v)
			}
			v.Plans = nil
			v.Meals = nil
			v.Measurements = nil
			v.Uses = nil
			v.Budgets = nil
			if !reflect.DeepEqual(v, initial) {
				t.Fatal(detail)
			}
		}
	}
	check()
	note := encode(map[string]any{"Date": date, "OperationID": "weekly-note", "Revision": initial.Revision, "Reflection": "今週のメモ"})
	send("week/reflection", note, 200)
	ios()
	initial.Revision++
	initial.Reflection = "今週のメモ"
	send("week/reflection", note, 200)
	check()
	next := read("2032-02-16", "budget")
	if next.Count != 0 || next.Spent != 0 || next.Reflection != "" || next.Missed != 0 {
		t.Fatal("翌週への重複", next)
	}
}
