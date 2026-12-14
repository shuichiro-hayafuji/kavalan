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
