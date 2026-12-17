//go:build postgreschecks

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkOwnerPolicies(t *testing.T, send func(string, string, int) string, plan *fixturePlan, restart func()) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		data, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(data)
	}
	decode := func(raw string, v any) {
		t.Helper()
		if e := json.Unmarshal([]byte(raw), v); e != nil {
			t.Fatal(e)
		}
	}
	ledger := func() consult.Ledger {
		t.Helper()
		var l consult.Ledger
		decode(send("purchases", "", 200), &l)
		return l
	}
	var id string
	for _, b := range ledger().Budgets {
		if b.Category == "交際費" && b.Start == "2032-04-15" {
			id = b.ID
		}
	}
	if id == "" {
		t.Fatal("missing budget")
	}
	edit := func(c consult.PolicyChange, op string, accept bool) {
		t.Helper()
		before := ledger()
		c.BudgetID = id
		var review consult.Review
		decode(send("facts/review", encode(consult.Intake{Version: before.Version, Policy: &c}), 200), &review)
		if review.ID == "" || !reflect.DeepEqual(before, ledger()) {
			t.Fatal("unconfirmed")
		}
		if !accept {
			send("facts/discard", encode(map[string]string{"ID": review.ID}), 200)
			if !reflect.DeepEqual(before, ledger()) {
				t.Fatal("discard")
			}
			return
		}
		send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: op}), 200)
		if ledger().Version == before.Version {
			t.Fatal("not saved")
		}
	}
	edit(consult.PolicyChange{Scope: "default", Text: "初期の方針"}, "policy-first", true)
	edit(consult.PolicyChange{Scope: "default", Text: "支出前に残額を確認"}, "policy-edit", true)
	edit(consult.PolicyChange{Scope: "window", Start: "2032-04-16", End: "2032-04-17", Text: "会食を優先"}, "policy-window", true)
	edit(consult.PolicyChange{Scope: "window", Start: "2032-04-18", End: "2032-04-19", Pause: true}, "policy-pause", true)
	edit(consult.PolicyChange{Text: "未採用の方針"}, "", false)
	saved := ledger()
	if saved.DefaultPolicies["交際費"] != "支出前に残額を確認" || len(saved.PolicyWindows) != 2 || saved.Policies[id] != "" {
		t.Fatal("saved scope")
	}
	restart()
	if !reflect.DeepEqual(saved, ledger()) {
		t.Fatal("restart")
	}
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	defer func() { plan.answer = nil }()
	for i, want := range []struct{ day, text, scope string }{
		{"15", "支出前に残額を確認", "全期間共通"},
		{"16", "会食を優先", "2032-04-16〜2032-04-17"},
		{"19", "", "2032-04-18〜2032-04-19は方針を休止"},
		{"20", "支出前に残額を確認", "全期間共通"},
	} {
		date := "2032-04-" + want.day
		calls := 0
		plan.answer = func(turn consult.Turn) string {
			calls++
			payload := encode(turn)
			if (i > 0 && strings.Contains(payload, "昼の予定")) || len(turn.Previous) != 0 ||
				strings.Contains(payload, "未採用の方針") || strings.Contains(payload, "初期の方針") {
				t.Fatal("stale policy")
			}
			if len(turn.History) == 0 {
				return encode(map[string]any{"Query": consult.Query{Kind: "policies", Start: date, End: date, Category: "交際費"}})
			}
			var out consult.Selection
			decode(turn.History[0].Result, &out)
			if len(out.Budgets) != 1 || out.Budgets[0].ID != id || out.PolicyScopes[id] != want.scope || out.Policies[id] != want.text || len(out.PolicySpans) != 0 {
				t.Fatal("policy", i)
			}
			if want.text == "" && len(out.Policies) != 0 {
				t.Fatal("paused")
			}
			return `{"Answer":"推定した支出の提案です。"}`
		}
		q := "別の相談です。" + date + "の交際費の方針を確認して"
		if i == 0 {
			q += "。今回だけ昼の予定を優先"
		}
		var reply consult.Reply
		decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": q, "Revision": i}), 200), &reply)
		if len(reply.Sources) != 1 || reply.Sources[0].Scope != "交際費 ・ "+date || len(reply.Proposals) != 0 {
			t.Fatal("出典の範囲", i)
		}
		detail := reply.Sources[0].Detail
		if want.text == "" {
			if !strings.Contains(detail, date+"　方針を休止中") || !strings.Contains(reply.Text, "対象日の方針は休止") || strings.Contains(reply.Text, "推定した支出") {
				t.Fatal("休止中の提案", i)
			}
		} else if !strings.Contains(detail, date+"　本人が設定した方針を参照") || strings.Contains(detail, want.text) || !strings.HasPrefix(reply.Text, "AIの解釈") || !strings.Contains(reply.Text, "推定した支出") {
			t.Fatal("出所", i)
		}
		if calls != 2 || reply.PreviousCount != 0 || reply.Revision != uint64(i+1) {
			t.Fatal("consultation", i)
		}
	}
	if !reflect.DeepEqual(saved, ledger()) {
		t.Fatal("temporary condition persisted")
	}
}
