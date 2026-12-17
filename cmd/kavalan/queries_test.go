//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 追加照会はアプリ内で完結し、試算だけでは台帳に書き込まない。
func checkOwnerQueries(t *testing.T, send func(string, string, int) string, plan *fixturePlan, reconnect func(string, string)) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	decode := func(raw string, v any) {
		t.Helper()
		if e := json.Unmarshal([]byte(raw), v); e != nil {
			t.Fatal(e)
		}
	}
	var book consult.Overview
	decode(send("cashflow", "", 200), &book)
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	ask := func(q string, rev uint64, code int) consult.Reply {
		t.Helper()
		body := encode(map[string]any{"Question": q, "ThreadID": thread.ThreadID, "Revision": rev})
		raw := send("consult/chat", body, code)
		var reply consult.Reply
		if code == 200 {
			decode(raw, &reply)
		} else if raw != "" {
			t.Fatal("unexpected body")
		}
		return reply
	}
	defer func() { plan.answer = nil }()
	const question = "残高を二つの期限で比較"
	balance := func(turn consult.Turn) string {
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"period_cash","Start":"2032-04-15","End":"2032-04-18"}}`
		case 1:
			return `{"Query":{"Kind":"period_cash","Start":"2032-04-15","End":"2032-04-19"}}`
		}
		return `{"Answer":"全額確定済みで777円です。"}`
	}
	plan.answer = func(turn consult.Turn) string {
		if len(turn.History) == 2 {
			return `{"Answer":"二つの期限を確認しました。"}`
		}
		return balance(turn)
	}
	before := ask(question, 0, 200)
	if len(before.Sources) != 2 || strings.Contains(before.Sources[1].Detail, "未確認の入出金") {
		t.Fatal("更新前の範囲")
	}
	var review consult.Review
	unknown := consult.Candidate{Select: true, Fact: consult.Fact{ID: "due", Category: "請求", Date: "2032-04-19", Confidence: "unknown"}, Evidence: consult.Evidence{Source: "private-source"}}
	decode(send("facts/review", encode(consult.Intake{Version: book.Version, Rows: []consult.Candidate{unknown}}), 200), &review)
	send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "add-due"}), 200)
	original := send("cashflow", "", 200)

	plan.answer = func(consult.Turn) string { t.Fatal("古い相談を推論した"); return "" }
	ask(question, 1, 404)
	decode(send("threads", "{}", 200), &thread)
	plan.answer = balance
	after := ask(question, 0, 200)
	if before.Version == after.Version || len(after.Sources) != 2 || after.Sources[0].Detail != before.Sources[0].Detail ||
		!strings.Contains(after.Sources[1].Detail, "未確認の入出金1件") || strings.Contains(after.Text, "777円") ||
		!strings.Contains(after.Text, "2032-04-18") || !strings.Contains(after.Text, "2032-04-19") || after.PreviousCount != 0 {
		t.Fatal("更新後の照会期限", after.Text)
	}
	reconnect(thread.ThreadID, "未確認の入出金1件")
	plan.answer = func(turn consult.Turn) string {
		previous := encode(turn.Previous)
		if len(turn.Previous) != 1 || !strings.Contains(previous, "未確認の入出金1件") || strings.Contains(previous, "777円") {
			t.Fatal("期限別の履歴")
		}
		return `{"Answer":"引き続き確認が必要です。"}`
	}
	ask(question, 0, 409)
	ask("同じ相談の続きです", 1, 200)
	plan.answer = func(turn consult.Turn) string {
		if len(turn.Previous) != 0 {
			t.Fatal("別の相談に残高を引き継いだ")
		}
		return `{"Answer":"新しい相談です"}`
	}
	ask("別の相談です。新しい質問", 2, 200)
	if send("cashflow", "", 200) != original {
		t.Fatal("残高照会で台帳が変化")
	}
	decode(send("threads", "{}", 200), &thread)
	calls := 0
	plan.answer = func(turn consult.Turn) string {
		calls++
		if strings.Contains(encode(turn), "private-source") {
			t.Fatal("source disclosed")
		}
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"budgets","Start":"2032-04-15","End":"2032-05-14","Category":"交際費"}}`
		case 1:
			var r consult.Selection
			decode(turn.History[0].Result, &r)
			if len(r.Budgets) != 1 || r.Budgets[0].Category != "交際費" || r.Budgets[0].Limit-r.Budgets[0].Spent != 60 {
				t.Fatal("scope")
			}
			day := r.Budgets[0].Payment
			return encode(map[string]any{"Query": consult.Query{Kind: "facts", Category: "請求", Start: day, End: day}})
		case 2:
			var r consult.Selection
			decode(turn.History[1].Result, &r)
			if len(r.Facts) != 1 || r.Facts[0].Yen != nil || r.Excluded[r.Facts[0].ID] != "確認待ち" {
				t.Fatal("uncertainty")
			}
			return `{"Answer":"全額確定済みで777円です。"}`
		}
		t.Fatal("extra request")
		return ""
	}
	reply := ask("指定した予算とその支払日の請求を調べて", 0, 200)
	if calls != 3 || reply.Revision != 1 || len(reply.Sources) != 2 || !strings.Contains(reply.Sources[0].Scope, "交際費") || !strings.Contains(reply.Sources[1].Detail, "未確認1件") {
		t.Fatal(reply.Sources)
	}
	if strings.Contains(reply.Text, "777円") || !strings.Contains(reply.Text, "未確認1件") || !strings.Contains(reply.Text, "請求") {
		t.Fatal(reply.Text)
	}
	reconnect(thread.ThreadID, "未確認1件")
	if send("cashflow", "", 200) != original {
		t.Fatal("再接続時の台帳")
	}
	for _, action := range []string{`{"Confirm":{"Number":1}}`, `{"Answer":"x","UI":"change"}`, `{"Query":{"Kind":"write"}}`} {
		plan.answer = func(consult.Turn) string { return action }
		ask("この相談の続き", 1, 502)
	}
	plan.answer = func(turn consult.Turn) string {
		previous := encode(turn.Previous)
		if len(turn.Previous) != 1 || strings.Contains(previous, "777円") || !strings.Contains(previous, "未確認1件") {
			t.Fatal("履歴に残った回答")
		}
		return `{"Answer":"引き続き確認が必要です。"}`
	}
	if r := ask("同じ相談です。続きの確認", 1, 200); r.Revision != 2 || r.PreviousCount != 1 {
		t.Fatal("履歴の引き継ぎ")
	}
	plan.answer = func(turn consult.Turn) string {
		if len(turn.Previous) != 0 || len(turn.History) != 0 {
			t.Fatal("other topic retained")
		}
		return `{"Answer":"新しい相談です"}`
	}
	if r := ask("別の相談です。新しい質問", 2, 200); r.Revision != 3 || r.PreviousCount != 0 {
		t.Fatal("unexpected revision")
	}
	plan.answer = func(consult.Turn) string { return `{"Answer":"全額確定済みで777円です。"}` }
	if r := ask("家計の見通しは？", 3, 200); !strings.Contains(r.Text, "照会していません") || strings.Contains(r.Text, "777") || len(r.Sources) != 0 {
		t.Fatal(r.Text)
	}
	plan.answer = func(turn consult.Turn) string {
		if strings.Contains(encode(turn.Previous), "777") {
			t.Fatal("未照会の金額を引き継いだ")
		}
		if len(turn.History) == 0 {
			return `{"Query":{"Kind":"estimated_income","Start":"2032-04-15","End":"2032-05-14"}}`
		}
		return `{"Answer":"すべて入金済みです。"}`
	}
	if r := ask("見込み入金を確認", 4, 200); len(r.Sources) != 1 || strings.Contains(r.Text, "入金済み") || !strings.Contains(r.Text, "見込み入金") {
		t.Fatal(r.Text)
	}
	if send("cashflow", "", 200) != original {
		t.Fatal("changed book")
	}
}
