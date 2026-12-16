//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
)

// 署名付きの架空ログインで、同じ本人の別セッションから本人用APIを操作する。
// 先行試験の入金、体重と予定を引き継ぎ、デモ専用の経路は使わない。
func checkDailyUse(t *testing.T, send func(string, string, int) string, restart func(), login func(string, string, int), client, route *string, key string) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	decode := func(s string, v any) {
		t.Helper()
		if err := json.Unmarshal([]byte(s), v); err != nil {
			t.Fatal(err)
		}
	}
	const date = "2032-02-13"
	const week = `{"Date":"2032-02-13","Detail":"plans"}`
	view := func() weekly.View {
		t.Helper()
		var v weekly.View
		decode(send("week/review", week, 200), &v)
		return v
	}
	*client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	initial := view()
	if initial.Average != 54000 || initial.Planned != 1 || initial.Missed != 0 {
		t.Fatal("initial")
	}
	var ledger consult.Ledger
	decode(send("purchases", "", 200), &ledger)
	save := func(in consult.Intake, op string) string {
		t.Helper()
		var review consult.Review
		decode(send("facts/review", encode(in), 200), &review)
		if review.ID == "" || review.Version != in.Version {
			t.Fatal(op, "review")
		}
		body := encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: op})
		raw := send("facts/confirm", body, 200)
		if raw != send("facts/confirm", body, 200) {
			t.Fatal("replay", op)
		}
		var result consult.Imported
		decode(raw, &result)
		if result.Version == "" || result.Version == in.Version {
			t.Fatal("revision", op)
		}
		return result.Version
	}
	// PCで食事を記録し、iPhoneから食べた量、体重と入金を訂正する。
	kcal := int64(320)
	meal := consult.Meal{ID: "morning", ItemID: "sample", Date: date, Slot: "朝", Units: 1000}
	lot := consult.Lot{ID: "fixture", Bought: date, Items: []consult.Food{{ID: "sample", Name: "fixture", Unit: "個", Units: 1000, Kcal: &kcal}}}
	input := consult.Intake{Version: ledger.Version, Food: &consult.FoodChange{Lot: &lot, Meals: []consult.Meal{meal}}}
	version := save(input, "meal")
	*client = "ios"
	if v := view(); v.Kcal != 320 || v.MealDays != 1 {
		t.Fatal("meal", v.Kcal, v.MealDays)
	}
	send("facts/review", encode(input), 409)
	meal.Units = 500
	version = save(consult.Intake{Version: version, Food: &consult.FoodChange{Meals: []consult.Meal{meal}}}, "correct-meal")
	weight := consult.DayChange{Date: date, Revision: initial.Revision, Grams: 53200, OperationID: "correct-weight"}
	send("day", encode(weight), 409)
	weight.OriginalDate = date
	send("day", encode(weight), 200)
	send("day", encode(weight), 200)
	weight.OperationID = "old-weight"
	send("day", encode(weight), 409)
	credit := int64(1250)
	version = save(consult.Intake{Version: version, Rows: []consult.Candidate{{Select: true, Evidence: consult.Evidence{Source: "fixture"}, Fact: consult.Fact{ID: "credit", Category: "入金", Date: "2032-02-20", Confidence: "confirmed", Yen: &credit}}}}, "correct-credit")
	var days map[string]msgraph.DayStatus
	decode(send("day/history", "{}", 200), &days)
	ids := days[key].Preview.Review.History.Included
	if len(ids) != 1 {
		t.Fatal("activities")
	}
	mark := func(missed bool) {
		t.Helper()
		send("day/missed", encode(map[string]any{"Key": key, "ID": ids[0], "Missed": missed}), 200)
	}
	mark(true)
	*client = "web"
	if v := view(); v.Missed != 1 {
		t.Fatal("missed")
	}
	mark(false)
	mark(false)
	flow := send("cashflow", "", 200)
	var overview consult.Overview
	decode(flow, &overview)
	if overview.Version != version || len(overview.Entries) != 1 || overview.Entries[0].Yen == nil || *overview.Entries[0].Yen != credit || overview.Entries[0].Date != "2032-02-20" {
		t.Fatal("credit not replaced")
	}
	for _, day := range overview.Planned.Days {
		want := int64(0)
		if day.Date >= "2032-02-20" {
			want = credit
		}
		if day.Closing != want {
			t.Fatal("duplicate payment", day.Date)
		}
	}
	check := func() {
		t.Helper()
		if v := view(); v.Average != 53200 || v.Weights != 1 || v.Kcal != 160 || v.MealDays != 1 || v.Planned != 1 || v.Missed != 0 {
			t.Fatal("summary", v)
		}
		if send("cashflow", "", 200) != flow {
			t.Fatal("cashflow mismatch")
		}
		*route = "chatgpt"
		for _, tc := range []struct{ question, want string }{
			{date + "の体重を教えて", "53.200 kg"},
			{date + "の食事を教えて", "160 kcal"},
			{date + "の予定を教えて", "計画1件"},
			{"3月14日まで、3月3日に旅行費700円なら", "1250円から550円"},
		} {
			var thread struct{ ThreadID string }
			decode(send("threads", "{}", 200), &thread)
			var reply consult.Reply
			decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": tc.question, "ExpectedVersion": version}), 200), &reply)
			if reply.Version != version || !strings.Contains(encode(reply), tc.want) {
				t.Fatal(tc.want, reply.Text, reply.Sources)
			}
		}
		*route = ""
	}
	check()
	send("logout", "{}", 204)
	send("week/review", week, 401)
	*client = "ios"
	check()
	restart()
	send("week/review", week, 401)
	login(fixture.Subject, fixture.IOSClient, 204)
	check()
	*client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	check()
}
