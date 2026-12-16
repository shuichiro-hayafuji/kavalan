//go:build postgreschecks

package main

import (
	"encoding/json"
	"reflect"
	"strings"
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
	consultWeek := func() {
		t.Helper()
		original := send("cashflow", "", 200)
		var chat struct{ ThreadID string }
		decode(send("threads", "{}", 200), &chat)
		*route = "chatgpt"
		defer func() { *route = ""; plan.answer = nil }()
		rev := uint64(0)
		ask := func(question string, status int) consult.Reply {
			t.Helper()
			raw := send("consult/chat", encode(map[string]any{"ThreadID": chat.ThreadID, "Question": question, "Revision": rev}), status)
			var r consult.Reply
			if status == 200 {
				rev++
				decode(raw, &r)
				if r.Revision != rev || len(r.Sources) != 1 || len(r.Proposals) > 0 {
					t.Fatal("週次照会", r)
				}
			} else if raw != "" {
				t.Fatal("失敗時の本文")
			}
			return r
		}
		const q = date + "の週の振り返り"
		plan.answer = func(consult.Turn) string { return `{"DayRead":{"Kind":"週の振り返り","Date":"2032-02-14"}}` }
		ask(q, 502)
		plan.expire = true
		ask(q, 401)
		plan.active = true
		plan.answer = func(turn consult.Turn) string {
			if len(turn.Previous)+len(turn.History) != 0 || len(turn.DaySkills) != 1 || strings.Contains(encode(turn), initial.Reflection) {
				t.Fatal("照会範囲")
			}
			return encode(map[string]any{"DayRead": turn.DaySkills[0]})
		}
		for _, tc := range []struct{ day, query, detail, contains string }{
			{date, "振り返り", "", "計12円"},
			{date, "予定の内訳", "plans", "実施状況は未確認"},
			{date, "食事の内訳", "meals", "160 kcal"},
			{date, "体重の内訳", "weight", "53.200 kg"},
			{date, "家計の内訳", "budget", "期間の予算残38円"},
			{"2032-06-09", "振り返り", "", "体重の記録はありません"},
		} {
			*route = ""
			v := read(tc.day, tc.detail)
			text, e := v.Summary(tc.detail)
			if e != nil {
				t.Fatal(e)
			}
			*route = "chatgpt"
			calls := len(plan.turns)
			got := ask(tc.day+"の週の"+tc.query, 200)
			if len(plan.turns) != calls+1 || got.Text != text || !strings.Contains(got.Text, tc.contains) || strings.Contains(got.Text, initial.Reflection) || strings.Contains(got.Text, "軽食") {
				t.Fatal(tc.query, got.Text)
			}
		}
		*route = ""
		if original != send("cashflow", "", 200) || !reflect.DeepEqual(read(date, ""), initial) {
			t.Fatal("週次照会で記録が変わりました")
		}
	}
	check()
	consultWeek()
	note := encode(map[string]any{"Date": date, "OperationID": "weekly-note", "Revision": initial.Revision, "Reflection": "今週のメモ"})
	send("week/reflection", note, 200)
	ios()
	initial.Revision++
	initial.Reflection = "今週のメモ"
	send("week/reflection", note, 200)
	check()
	consultWeek()
	next := read("2032-02-16", "budget")
	if next.Count != 0 || next.Spent != 0 || next.Reflection != "" || next.Missed != 0 {
		t.Fatal("翌週への重複", next)
	}
}
