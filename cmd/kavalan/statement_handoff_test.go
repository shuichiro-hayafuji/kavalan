//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

func checkStatementHandoff(t *testing.T, send func(string, string, int) string, restart func(string, connections)) {
	t.Helper()
	encode := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	flow := func() consult.Overview {
		var f consult.Overview
		if json.Unmarshal([]byte(send("cashflow", "", 200)), &f) != nil || len(f.Required.Days) == 0 {
			t.Fatal("overview")
		}
		return f
	}
	restart("web", connections{})
	before := flow()
	date := before.Required.Days[len(before.Required.Days)-1].Date
	start := time.Now().UTC().Add(-time.Hour)
	transfer := statement.Transfer{Report: statement.Report{Run: statement.Run{ID: strings.Repeat("3", 32), Service: "smbc", Alias: "trial", From: date, Through: date, Started: start}, Finished: start.Add(time.Minute), Outcome: "auth_required"}}
	open := func(code int) *consult.CSVReview {
		t.Helper()
		raw := send("facts/statement", encode(map[string]any{"Version": flow().Version, "Transfer": transfer}), code)
		if code != 200 {
			return nil
		}
		var result struct {
			Report statement.Report
			Batch  *consult.CSVReview
		}
		if json.Unmarshal([]byte(raw), &result) != nil || encode(result.Report) != encode(transfer.Report) {
			t.Fatal("report")
		}
		return result.Batch
	}
	if open(200) != nil {
		t.Fatal("interrupted")
	}
	transfer.CSV = "kind,source,id,date,yen,category,confidence,included\nbank,trial,one," + date + ",73,見本入金,confirmed,false\nbank,trial,two," + date + ",83,未選択,confirmed,false\n"
	saved := start.Add(-time.Second)
	transfer.Report.Outcome = "saved"
	transfer.Report.Saved = &saved
	transfer.Report.Digest = statement.Digest(transfer.CSV)
	open(422)
	saved = start.Add(time.Second)
	batch := open(200)
	if batch == nil || len(batch.Rows) != 2 || batch.LastImport != nil || batch.StatementKey == "" || encode(flow()) != encode(before) {
		t.Fatal("statement preview")
	}
	row := batch.Rows[0].Candidate
	row.Select = true
	var review consult.Review
	req := consult.Intake{StatementKey: batch.StatementKey, Version: batch.Version, Rows: []consult.Candidate{row}}
	if json.Unmarshal([]byte(send("facts/review", encode(req), 200)), &review) != nil || review.ID == "" {
		t.Fatal("select")
	}
	op := encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "statement-owner-import"})
	first := send("facts/confirm", op, 200)
	restart("ios", connections{})
	if send("facts/confirm", op, 200) != first {
		t.Fatal("replay")
	}
	after := flow()
	i := len(before.Required.Days) - 1
	if len(after.Required.Days) != i+1 || after.Required.Days[i].Closing != before.Required.Days[i].Closing+73 {
		t.Fatal("unexpected balance")
	}
	reopened := open(200)
	if reopened == nil || reopened.LastImport == nil || reopened.LastImport.Selected != 1 || len(reopened.Rows) != 2 || reopened.Rows[0].Status != "registered" || reopened.Rows[1].Status == "registered" {
		t.Fatal("lost registration")
	}

	// iOSで確定した要確認件数を、再起動後にWebで同じ請求から取得する。
	transfer.Report.ID = strings.Repeat("4", 32)
	transfer.Report.Service, transfer.Report.Alias = "myjcb", "trial-jcb"
	transfer.CSV = "invoice,card,payment,amount,count,refunds,missing_use,missing_amount,verified,skip_count,skip_yen,changed,pending_payment\nmyjcb,trial-jcb," + date + ",59,1,0,0,0,false,0,0,0,2\n"
	transfer.Report.Digest = statement.Digest(transfer.CSV)
	var candidate struct {
		Invoice struct {
			StatementKey   string
			PendingPayment int
		}
	}
	raw := send("facts/statement", encode(map[string]any{"Version": after.Version, "Transfer": transfer}), 200)
	if json.Unmarshal([]byte(raw), &candidate) != nil || candidate.Invoice.StatementKey == "" || candidate.Invoice.PendingPayment != 2 {
		t.Fatal("missing pending count")
	}
	input := consult.ScheduleInput{Version: after.Version, StatementKey: candidate.Invoice.StatementKey,
		InvoiceSource: &consult.InvoiceSource{Service: "myjcb", Alias: "trial-jcb", Payment: date},
		Bills:         []consult.Bill{{Card: "trial-jcb", Payment: date, Amount: 59, Confirmed: true}}}
	var bill consult.ScheduleReview
	if json.Unmarshal([]byte(send("facts/schedule", encode(input), 200)), &bill) != nil || bill.ID == "" {
		t.Fatal("invoice preview")
	}
	send("facts/confirm", encode(consult.ConfirmImport{ID: bill.ID, Version: bill.Version, OperationID: "trial-jcb-confirm"}), 200)
	restart("web", connections{})
	current := flow()
	found := 0
	for _, entry := range current.Entries {
		if inv := entry.Invoice; inv != nil && inv.Card == "trial-jcb" {
			found++
			if inv.PendingPayment != 2 || inv.Total != 59 {
				t.Fatal("incorrect invoice after restart")
			}
		}
	}
	if found != 1 || current.Required.Days[i].Closing != after.Required.Days[i].Closing-59 {
		t.Fatal("invoice was lost or counted twice")
	}
}
