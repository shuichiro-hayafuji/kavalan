package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

func receiptFile(service, csv string) statementInput {
	now := time.Unix(1600000000, 0).UTC()
	report := statement.Report{Run: statement.Run{ID: strings.Repeat("1", 32), Service: service, Alias: "alpha", From: "2032-02-01", Through: "2032-02-28", Started: now}, Finished: now, Saved: &now, Outcome: "saved", Digest: statement.Digest(csv)}
	return statementInput{"v1", statement.Transfer{Report: report, CSV: csv}}
}

func TestStatementReceipt(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	in := receiptFile("smbc", header+bank+strings.Replace(bank, ",1,2032-02-15", ",2,2032-02-16", 1))
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, nil)
	preview := func() CSVReview {
		t.Helper()
		in.Version = b.Snapshot().Version
		data, _ := json.Marshal(in)
		w := request(h, "facts/statement", string(data))
		var r statementResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Batch == nil || r.Batch.StatementKey == "" {
			t.Fatal(w)
		}
		return *r.Batch
	}
	a := preview()
	row := a.Rows[0].Candidate
	row.Select = true
	review := Intake{StatementKey: a.StatementKey, Version: a.Version, Rows: []Candidate{row}}
	invalid := row
	invalid.Fact.ID = "csv/foreign"
	bad := review
	bad.Rows = []Candidate{invalid}
	if _, err := b.ReviewFacts(bad); !errors.Is(err, ErrCandidate) {
		t.Fatal(err)
	}
	r, err := b.ReviewFacts(review)
	if err != nil || r.ID == "" {
		t.Fatal(err)
	}
	b.Discard(r.ID)
	if preview().LastImport != nil {
		t.Fatal("discard persisted")
	}
	r, err = b.ReviewFacts(review)
	if err != nil {
		t.Fatal(err)
	}
	cmd := ConfirmImport{r.ID, r.Version, "chosen"}
	if _, err = b.Import(cmd); err != nil {
		t.Fatal(err)
	}
	first := preview()
	if first.LastImport == nil || first.LastImport.Selected != 1 || first.LastImport.Confirmed.IsZero() || first.Rows[0].Status != "registered" || first.Rows[1].Status == "registered" {
		t.Fatal(first)
	}
	b = openTest(t, p, z)
	if _, err = b.Import(cmd); err != nil {
		t.Fatal(err)
	}
	if next := preview(); next.LastImport == nil || *next.LastImport != *first.LastImport {
		t.Fatal("restart or retry")
	}
	in.Transfer.Report.ID = strings.Repeat("2", 32)
	if preview().LastImport != nil {
		t.Fatal("different run")
	}
}
func TestStatementInvoiceReceipt(t *testing.T) {
	b := testBook(t)
	in := receiptFile("amex", "invoice,card,payment,amount,count,refunds,prior_payments\namex,alpha,2032-02-16,14,1,0,0\n")
	in.Version = b.Snapshot().Version
	r, err := b.statementReview(in)
	if err != nil || r.Invoice == nil {
		t.Fatal(err)
	}
	src := InvoiceSource{"amex", "other", "2032-02-16"}
	s := ScheduleInput{StatementKey: r.Invoice.StatementKey, InvoiceSource: &src, Version: in.Version, Bills: []Bill{{Card: "alpha", Payment: src.Payment, Amount: 14, Confirmed: true}}}
	if _, err = b.ReviewSchedule(s); !errors.Is(err, ErrCandidate) {
		t.Fatal(err)
	}
	src.Alias = "alpha"
	rev, err := b.ReviewSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{rev.ID, rev.Version, "invoice"}); err != nil {
		t.Fatal(err)
	}
	in.Version = b.Snapshot().Version
	s.Version = in.Version
	if _, err = b.ReviewSchedule(s); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	r, err = b.statementReview(in)
	if err != nil || r.Invoice.LastImport == nil || r.Invoice.LastImport.Selected != 1 {
		t.Fatal(err)
	}
}

func TestMyJCBPendingPaymentHistory(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	const header = "invoice,card,payment,amount,count,refunds,missing_use,missing_amount,verified,skip_count,skip_yen,changed"
	const row = "myjcb,alpha,2032-02-16,14,1,0,0,0,false,0,0,0"
	preview := func(pending bool) ScheduleReview {
		t.Helper()
		csv := header + "\n" + row + "\n"
		if pending {
			csv = header + ",pending_payment\n" + row + ",2\n"
		}
		in := receiptFile("myjcb", csv)
		in.Version = b.Snapshot().Version
		r, err := b.statementReview(in)
		if err != nil || r.Invoice == nil {
			t.Fatal(err)
		}
		src := InvoiceSource{"myjcb", "alpha", "2032-02-16"}
		rev, err := b.ReviewSchedule(ScheduleInput{StatementKey: r.Invoice.StatementKey, InvoiceSource: &src, Version: in.Version, Bills: []Bill{{Card: "alpha", Payment: src.Payment, Amount: 14, Confirmed: true}}})
		if err != nil {
			t.Fatal(err)
		}
		return rev
	}
	check := func(want int) {
		t.Helper()
		bills, err := b.Snapshot().invoiceSummaries(Query{Category: "alpha", Start: "2032-02-16", End: "2032-02-16"})
		if err != nil || len(bills) != 1 {
			t.Fatal(err, bills)
		}
		bill := bills[0]
		if bill.Total != 14 || bill.Unassigned != 14 || bill.Pending != 0 || bill.PendingPayment != want || strings.Contains(bill.Description(), "Ｃリ2件") != (want == 2) {
			t.Fatal(bill)
		}
	}
	confirm := func(rev ScheduleReview, op string) {
		t.Helper()
		cmd := ConfirmImport{rev.ID, rev.Version, op}
		if _, err := b.Import(cmd); err != nil {
			t.Fatal(err)
		}
		b = openTest(t, p, z)
		if _, err := b.Import(cmd); err != nil {
			t.Fatal(err)
		}
	}
	confirm(preview(true), "initial")
	check(2)
	if r := preview(true); r.ID != "" {
		t.Fatal("同一明細で再登録が発生")
	}
	update := preview(false)
	if update.ID == "" || len(update.Changes) != 0 {
		t.Fatal("件数だけの変更を確認できない")
	}
	check(2)
	b.Discard(update.ID)
	check(2)
	confirm(preview(false), "clear")
	check(0)
	confirm(preview(true), "restore")
	check(2)
}
