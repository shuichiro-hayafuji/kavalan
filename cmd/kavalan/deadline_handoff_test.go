//go:build postgreschecks

package main

import (
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func checkDeadlineHandoff(t *testing.T, send func(string, string, int) string, plan *fixturePlan, reconnect func(string, string, int)) {
	t.Helper()
	defer func() { plan.answer = nil }()
	encode, decode := handoffJSON(t)
	const earlier, later = "2032-04-18", "2032-04-19"
	const expenses = "未確認の出金を含めると副業はいくら必要？"
	add := func(id string, amount int64) {
		t.Helper()
		var flow consult.Overview
		decode(send("cashflow", "", 200), &flow)
		row := consult.Candidate{Select: true, Fact: consult.Fact{ID: id, Category: "試験用の未確認支出", Date: later, Confidence: "unknown", Yen: &amount}, Evidence: consult.Evidence{Source: "fixture"}}
		var review consult.Review
		decode(send("facts/review", encode(consult.Intake{Version: flow.Version, Rows: []consult.Candidate{row}}), 200), &review)
		send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "add-" + id}), 200)
	}
	add("pending-a", -11)
	before := send("cashflow", "", 200)
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	ask := func(rev int, q string) consult.Reply {
		t.Helper()
		var r consult.Reply
		decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": q, "Revision": rev}), 200), &r)
		if r.Revision != uint64(rev+1) || len(r.Proposals) != 0 || strings.Contains(r.Text, "試験用の未確認支出") {
			t.Fatal(r.Text)
		}
		return r
	}
	plan.answer = func(turn consult.Turn) string {
		if len(turn.History) < 2 {
			end := []string{earlier, later}[len(turn.History)]
			return encode(map[string]any{"Query": consult.Query{Kind: "period_cash", Start: "2032-04-15", End: end}})
		}
		return `{"Answer":"未確認の出金はありません"}`
	}
	initial := ask(0, "残高の期限を比較")
	if len(initial.Sources) != 2 || strings.Contains(initial.Text, "未確認の出金はありません") {
		t.Fatal(initial.Text)
	}
	plan.answer = func(consult.Turn) string { t.Fatal("相談の期限が失われました"); return "" }
	reconnect(thread.ThreadID, "Deadlines", 1)
	choice := ask(1, expenses)
	if len(choice.DraftChoices) != 2 || choice.DraftChoices[0] != earlier+"まで" || choice.DraftChoices[1] != later+"まで" {
		t.Fatal(choice.Text)
	}
	reconnect(thread.ThreadID, "Deadlines", 2)
	send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": expenses, "Revision": 1}), 409)
	a := ask(2, choice.DraftChoices[0])
	if len(a.Funding) != 1 || a.Funding[0].Through != earlier {
		t.Fatal(a.Text)
	}
	reconnect(thread.ThreadID, "Deadlines", 3)
	detail := ask(3, later+"までの未確認の内訳は？")
	if len(detail.Sources) != 1 || detail.Sources[0].FactQuery == nil || detail.Sources[0].FactQuery.End != later {
		t.Fatal(detail.Text)
	}
	var rows []consult.EvidenceRow
	decode(send("consult/evidence", encode(consult.EvidenceRequest{Version: detail.Version, Query: *detail.Sources[0].FactQuery}), 200), &rows)
	if len(rows) != 2 {
		t.Fatal("対象日の未確認分", len(rows))
	}
	reconnect(thread.ThreadID, "Deadlines", 4)
	b := ask(4, expenses)
	if len(b.Funding) != 1 || b.Funding[0].Through != later || b.Funding[0].PendingAmount-a.Funding[0].PendingAmount != 11 {
		t.Fatal(a.Text, b.Text)
	}
	if before != send("cashflow", "", 200) {
		t.Fatal("試算で家計を変更")
	}
	add("pending-b", -17)
	send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": expenses, "ExpectedVersion": initial.Version, "Revision": 5}), 409)
	decode(send("threads", "{}", 200), &thread)
	fresh := ask(0, later+"までの"+expenses)
	if len(fresh.Funding) != 1 || fresh.Funding[0].PendingAmount-b.Funding[0].PendingAmount != 17 {
		t.Fatal(fresh.Text)
	}
	plan.answer = func(turn consult.Turn) string {
		if len(turn.Previous) != 0 {
			t.Fatal("別相談への混入")
		}
		return `{"Answer":"新しい相談です"}`
	}
	if r := ask(1, "別の相談です。未確認の内訳は？"); len(r.Funding) > 0 || len(r.Sources) > 0 || r.PreviousCount != 0 {
		t.Fatal(r.Text)
	}
}
