//go:build postgreschecks

package main

import (
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// checkDeadlineHandoff で未確認のまま残した二件の一方だけを確定する。
func checkPendingHandoff(t *testing.T, send func(string, string, int) string, connect func(string)) {
	t.Helper()
	encode, decode := handoffJSON(t)
	flow := func() consult.Overview {
		t.Helper()
		var o consult.Overview
		decode(send("cashflow", "", 200), &o)
		if o.AwaitingExpenses == nil || o.Pending == nil || len(o.Required.Days) == 0 {
			t.Fatal("未確認の支出がない")
		}
		return o
	}
	connect("web")
	before := flow()
	request := consult.EvidenceRequest{Version: before.Version, Query: consult.Query{Kind: "room_unknown"}, IncludeAwaitingExpenses: true, Through: "2032-04-19"}
	evidence := func() []consult.EvidenceRow {
		t.Helper()
		var rows []consult.EvidenceRow
		decode(send("consult/evidence", encode(request), 200), &rows)
		return rows
	}
	key := ""
	for _, r := range evidence() {
		if r.Category == "試験用の未確認支出" && r.Yen != nil && *r.Yen == -11 && r.TrialDebit {
			key = r.PendingKey
		}
	}
	if key == "" {
		t.Fatal("修正対象の照合キーがない")
	}
	connect("ios")
	var pending struct {
		Version string
		Rows    []consult.RowReview
	}
	decode(send("facts/pending", "", 200), &pending)
	var row consult.Candidate
	for _, r := range pending.Rows {
		if r.PendingKey == key {
			row = r.Candidate
		}
	}
	if pending.Version != before.Version || row.Fact.ID != "pending-a" || row.Select {
		t.Fatal("別端末の候補が一致しない")
	}
	row.Select = true
	row.Fact.Confidence = "confirmed"
	intake := encode(consult.Intake{Version: before.Version, Rows: []consult.Candidate{row}})
	var review consult.Review
	decode(send("facts/review", intake, 200), &review)
	confirm := encode(consult.ConfirmImport{Version: before.Version, ID: review.ID, OperationID: "pending-confirm"})
	saved := send("facts/confirm", confirm, 200)
	connect("web")
	send("consult/evidence", encode(request), 409)
	send("facts/review", intake, 409)
	if send("facts/confirm", confirm, 200) != saved {
		t.Fatal("再送の結果が違う")
	}
	after := flow()
	if after.Version == before.Version || before.Pending.Awaiting-after.Pending.Awaiting != 1 || before.AwaitingExpenses.Amount-after.AwaitingExpenses.Amount != 11 || before.Required.Days[len(before.Required.Days)-1].Closing-after.Required.Days[len(after.Required.Days)-1].Closing != 11 {
		t.Fatal("確定分と試算の差額が一致しない")
	}
	request.Version = after.Version
	remain := 0
	for _, r := range evidence() {
		if r.Category == "試験用の未確認支出" {
			if !r.TrialDebit || r.Yen == nil || *r.Yen != -17 || r.PendingKey == "" || r.PendingKey == key {
				t.Fatal("確定した行が試算に残った")
			}
			remain++
		}
	}
	if remain != 1 {
		t.Fatal(remain)
	}
}
