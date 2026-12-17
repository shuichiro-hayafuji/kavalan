//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func handoffJSON(t *testing.T) (func(any) string, func(string, any)) {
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
	return encode, decode
}

// 模擬端末間で請求額を再照会する。会話の履歴に前回の金額を複製しない。
func checkInvoiceHandoff(t *testing.T, send func(string, string, int) string, plan *fixturePlan, reconnect func(string, string, int)) {
	t.Helper()
	encode, decode := handoffJSON(t)
	var book consult.Overview
	decode(send("cashflow", "", 200), &book)
	var thread struct{ ThreadID string }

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

	var review consult.ScheduleReview
	bills := []consult.Bill{{Card: "試験用", Payment: "2032-04-21", Amount: 35, Confirmed: true}, {Card: "試験用", Payment: "2032-05-21", Amount: 46}}
	decode(send("facts/schedule", encode(consult.ScheduleInput{Version: book.Version, Bills: bills}), 200), &review)
	send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "invoice-sample"}), 200)
	original := send("cashflow", "", 200)
	decode(send("threads", "{}", 200), &thread)
	plan.answer = func(turn consult.Turn) string {
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"invoices","Category":"対象外","Start":"2032-05-01","End":"2032-05-31"}}`
		case 1:
			return `{"Query":{"Kind":"invoices","Category":"試験用","Start":"2032-05-01","End":"2032-05-31"}}`
		}
		return `{"Answer":"全額777円で確定です。"}`
	}
	r := ask("カードの請求内訳", 0, 200)
	if len(r.Sources) != 2 || !strings.Contains(r.Text, "見つかりません") || !strings.Contains(r.Text, "46円（見込み）") || strings.Contains(r.Text, "777円") {
		t.Fatal(r.Text)
	}
	reconnect(thread.ThreadID, "カード請求をアプリ内で確認", 1)
	plan.answer = func(turn consult.Turn) string {
		if len(turn.Previous) != 1 || strings.Contains(encode(turn.Previous), "円") {
			t.Fatal("請求額の混入")
		}
		if len(turn.History) == 0 {
			return `{"Query":{"Kind":"invoice_month_change","Category":"試験用","Start":"2032-04-01","End":"2032-05-31"}}`
		}
		return `{"Answer":"777円増えます。"}`
	}
	r = ask("5月の前月比は？", 1, 200)
	if !strings.Contains(r.Text, "前月比 +11円") || strings.Contains(r.Text, "777円") {
		t.Fatal(r.Text)
	}
	reconnect(thread.ThreadID, "カード請求をアプリ内で確認", 2)
	plan.answer = func(consult.Turn) string { t.Fatal("請求の比較条件が消えています"); return "" }
	ask("前回比は？", 1, 409)
	if trial := ask("前回比は？", 2, 200); !strings.Contains(trial.Text, "初回登録") {
		t.Fatal(trial.Text)
	}
	plan.answer = func(turn consult.Turn) string {
		if len(turn.Previous) != 0 || len(turn.History) != 0 {
			t.Fatal("別の相談に混入")
		}
		return `{"Answer":"別の相談です。"}`
	}
	if fresh := ask("別の相談です。翌月は？", 3, 200); len(fresh.Sources) != 0 || fresh.PreviousCount != 0 {
		t.Fatal(fresh.Text)
	}
	if original != send("cashflow", "", 200) {
		t.Fatal("照会による家計変更")
	}
}
