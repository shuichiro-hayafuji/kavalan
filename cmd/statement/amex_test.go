package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
	"golang.org/x/text/encoding/japanese"
)

//go:embed testdata/amex.csv
var amexRows string

//go:embed testdata/amex.json
var screen string

func amexFiles(t *testing.T, rows, bill string) string {
	t.Helper()
	var path bytes.Buffer
	if err := run([]string{"begin", t.TempDir(), "amex", "sample", "2032-02-14", "2032-02-16"}, &path); err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(path.String())
	data, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(rows))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "amex.csv"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if bill != "" {
		if err = os.WriteFile(filepath.Join(dir, "bill.json"), []byte(bill), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestInvoiceToBank(t *testing.T) {
	b, post, _ := handoff(t)
	tr := finish(t, amexFiles(t, amexRows, screen), "amex_csv", "saved")
	if strings.Contains(tr.CSV, "架空") || strings.Contains(tr.CSV, "2032-01") || strings.Contains(tr.CSV, "-100") {
		t.Fatal("detail exposed")
	}
	var response struct {
		Batch   *consult.CSVReview
		Invoice *statement.Invoice
	}
	post("statement", map[string]any{"Version": "v1", "Transfer": tr}, &response, 200)
	v := response.Invoice
	if response.Batch != nil || v == nil || v.Count != 4 || v.Refunds != 1 || v.PriorPayments != 1 || v.Amount != 127 || v.Card != "sample" || v.Payment != "2032-02-15" || len(b.Snapshot().Facts) > 0 {
		t.Fatal("incorrect summary", response)
	}
	apply := func(id, version, op string) {
		t.Helper()
		var receipt consult.Imported
		post("confirm", consult.ConfirmImport{ID: id, Version: version, OperationID: op}, &receipt, 200)
	}
	prior := consult.Bill{Card: v.Card, Payment: "2032-02-16", Amount: 110}
	var plan consult.ScheduleReview
	post("schedule", consult.ScheduleInput{Version: "v1", Bills: []consult.Bill{prior}}, &plan, 200)
	apply(plan.ID, plan.Version, "prior")
	bill := consult.Bill{Card: v.Card, Payment: v.Payment, Amount: v.Amount, Confirmed: true}
	review, err := b.ReviewSchedule(consult.ScheduleInput{Version: b.Snapshot().Version, Bills: []consult.Bill{bill}})
	if err != nil || len(review.BillDifferences) != 1 || review.BillDifferences[0].Delta != 17 || review.After.Forecast.Days[2].Closing != 73 || review.After.Forecast.Days[3].Closing != 73 {
		t.Fatal("bill delta", err)
	}
	apply(review.ID, review.Version, "invoice")
	again, err := b.ReviewSchedule(consult.ScheduleInput{Version: b.Snapshot().Version, Bills: []consult.Bill{bill}})
	if err != nil || again.ID != "" || len(b.Snapshot().Facts) != 1 {
		t.Fatal("duplicate invoice", err)
	}
	s := b.Snapshot()
	bank, err := s.ParseCSV(consult.CSVInput{Version: s.Version, CSV: "kind,source,id,date,yen,category,confidence,included\nbank,alpha,ref,2032-02-15,-127,見本引落,confirmed,false\n"})
	if err != nil {
		t.Fatal(err)
	}
	c := bank.Rows[0].Candidate
	c.Select = true
	in := consult.Intake{Version: s.Version, Rows: []consult.Candidate{c}}
	match, err := b.ReviewFacts(in)
	if err != nil || len(match.Pairs) != 1 || match.ID != "" {
		t.Fatal("confirm required", err)
	}
	in.Decisions = []consult.Decision{{CSV: c.Fact.ID, Scheduled: match.Pairs[0].Scheduled.ID, Choice: "same"}}
	result, err := b.ReviewFacts(in)
	if err != nil || result.After.Forecast.Days[3].Closing != 73 {
		t.Fatal("double debit", err)
	}
	apply(result.ID, result.Version, "bank")
}

func TestRejectUnverifiedAmex(t *testing.T) {
	for name, files := range map[string][2]string{
		"missing":      {amexRows, ""},
		"unconfirmed":  {amexRows, strings.Replace(screen, "true", "false", 1)},
		"wrong_total":  {amexRows, strings.Replace(screen, "127", "27", 1)},
		"wrong_day":    {amexRows, strings.Replace(screen, "02-15", "03-15", 1)},
		"other_period": {strings.Replace(amexRows, "1/18", "1/17", 1), screen},
		"same_sum":     {strings.Replace(strings.Replace(amexRows, ",70,", ",71,", 1), ",70,", ",69,", 1), screen},
		"unknown_kind": {amexRows, strings.Replace(screen, "prior_payment", "other", 1)},
		"wrong_sign":   {amexRows, strings.Replace(screen, "refund", "charge", 1)},
		"extra":        {amexRows + "2032/1/15,2032/1/17,架空店,70,,\n", screen},
		"missing_row":  {strings.Replace(amexRows, "2032/1/15,2032/1/17,架空店,70,,\n", "", 1), screen},
		"stale":        {amexRows, screen},
	} {
		t.Run(name, func(t *testing.T) {
			dir := amexFiles(t, files[0], files[1])
			if name == "stale" {
				old := time.Now().Add(-time.Hour)
				if err := os.Chtimes(filepath.Join(dir, "bill.json"), old, old); err != nil {
					t.Fatal(err)
				}
			}
			if finish(t, dir, "amex_csv", "invalid_file").CSV != "" {
				t.Fatal("invalid invoice")
			}
		})
	}
}

func TestAmexIssuedColumns(t *testing.T) {
	issued := strings.NewReplacer("利用日", "ご利用日", "利用内容", "ご利用内容").Replace(amexRows)
	convert := func(input string) string {
		t.Helper()
		return finish(t, amexFiles(t, input, screen), "amex_csv", "saved").CSV
	}
	if convert(issued) != convert(amexRows) {
		t.Fatal("invoice changed")
	}
	raw, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(issued))
	if err != nil {
		t.Fatal(err)
	}
	monthly, err := statement.MonthlyCharges("amex", "sample", [][]byte{raw, []byte(amexRows)}, "2032-03-01")
	if err != nil || monthly.Overlaps != 2 || len(monthly.Origins) != 2 || monthly.Excluded != 4 {
		t.Fatal("reissue must preserve transaction IDs and exclusions")
	}
	for _, bad := range []string{
		strings.Replace(issued, "ご利用日", "利用日", 1),
		strings.Replace(issued, "ご利用内容", "利用内容", 1),
		strings.Replace(issued, "ご利用日,データ処理日", "データ処理日,ご利用日", 1),
		strings.Replace(issued, "金額,海外通貨利用金額", "海外通貨利用金額,金額", 1),
	} {
		if _, err := statement.MonthlyCharges("amex", "sample", [][]byte{[]byte(bad)}, "2032-03-01"); err == nil {
			t.Fatal("unexpected columns accepted")
		}
		finish(t, amexFiles(t, bad, screen), "amex_csv", "invalid_file")
	}
}
