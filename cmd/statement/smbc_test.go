package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
	"golang.org/x/text/encoding/japanese"
)

const (
	columns  = "年月日,お引出し,お預入れ,お取り扱い内容,残高,メモ,ラベル\r\n"
	incoming = "2032/02/14,,\"1,050\",架空入金,\"1,400\",自由記述,分類\r\n"
	debit1   = "2032/2/15,75,,見本店,\"1,325\",,\r\n"
	debit2   = "2032/2/15,75,,見本店,\"1,250\",,\r\n"
	last     = "2032/02/16,30,,見本店,1220,,\r\n"
)

func sourceFile(t *testing.T, dir, body string) string {
	t.Helper()
	data, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "smbc.csv"), data, 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSMBCHandoff(t *testing.T) {
	b, post, preview := handoff(t)
	convert := func(from, through, body string) statement.Transfer {
		t.Helper()
		tr := finish(t, sourceFile(t, beginRange(t, from, through), columns+body), "smbc_csv", "saved")
		for _, private := range []string{"架空入金", "自由記述", "分類", "見本店", "1,325", "残高"} {
			if strings.Contains(tr.CSV, private) {
				t.Fatal("raw field in transfer")
			}
		}
		return tr
	}
	apply := func(batch *consult.CSVReview, op string, n int) {
		t.Helper()
		in := consult.Intake{Version: batch.Version}
		for _, row := range batch.Rows {
			if row.Candidate.Select {
				t.Fatal("preselected")
			}
			if row.Status == "registered" {
				continue
			}
			c := row.Candidate
			c.Select = true
			c.Distinct = row.Status == "review"
			in.Rows = append(in.Rows, c)
		}
		var review consult.Review
		post("review", in, &review, 200)
		if review.ID == "" {
			t.Fatal("no review")
		}
		var saved consult.Imported
		post("confirm", consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: op}, &saved, 200)
		if saved.Count != n {
			t.Fatal(saved.Count)
		}
	}
	first := convert("2032-02-14", "2032-02-15", incoming+debit1+debit2)
	batch := preview(first, 200)
	if len(batch.Rows) != 3 || batch.Income != 1050 || batch.Expense != 150 || batch.Rows[1].Status != "review" || batch.Rows[2].Status != "review" || batch.Rows[1].Candidate.Fact.ID == batch.Rows[2].Candidate.Fact.ID {
		t.Fatal("same payments lost")
	}
	apply(batch, "first", 3)
	again := preview(first, 200)
	for _, row := range again.Rows {
		if row.Status != "registered" {
			t.Fatal("replayed")
		}
	}
	// 期間の一部を逆順で再取得。メモが変わっても同じ取引を識別する。
	more := preview(convert("2032-02-15", "2032-02-16", last+strings.Replace(debit2, ",,\r\n", ",訂正,\r\n", 1)+debit1), 200)
	if len(more.Rows) != 3 || more.Rows[0].Status != "new" || more.Rows[1].Status != "registered" || more.Rows[2].Status != "registered" {
		t.Fatal("overlap")
	}
	apply(more, "next", 1)
	var income, expense int64
	s := b.Snapshot()
	for _, f := range s.Facts {
		if *f.Yen > 0 {
			income += *f.Yen
		} else {
			expense -= *f.Yen
		}
	}
	if len(s.Facts) != 4 || income != 1050 || expense != 180 {
		t.Fatal("reconciliation")
	}
}

func TestSMBCUnresolved(t *testing.T) {
	_, _, preview := handoff(t)
	tr := finish(t, sourceFile(t, begin(t), columns+debit1+"2032/2/15,,75,返金,1400,,\r\n"+debit1), "smbc_csv", "saved")
	batch := preview(tr, 200)
	if len(batch.Rows) != 3 {
		t.Fatal("lost rows")
	}
	for _, i := range []int{0, 2} {
		row := batch.Rows[i]
		if row.Status != "review" || row.Candidate.Fact.ID != "" {
			t.Fatal("ambiguous identity")
		}
	}
}

func TestSMBCReject(t *testing.T) {
	for name, data := range map[string]string{
		"header":    strings.Replace(columns, "ラベル", "他", 1) + incoming,
		"empty":     columns,
		"date":      columns + strings.Replace(incoming, "02/14", "02/30", 1),
		"outside":   columns + strings.Replace(incoming, "02/14", "02/13", 1),
		"amount":    columns + strings.Replace(incoming, "1,050", "10,50", 1),
		"both":      columns + strings.Replace(debit1, "75,,", "75,50,", 1),
		"neither":   columns + strings.Replace(debit1, "75,,", ",,", 1),
		"negative":  columns + strings.Replace(debit1, "75,,", "-75,,", 1),
		"balance":   columns + incoming + debit2,
		"reordered": columns + incoming + debit1 + incoming,
		"extra":     columns + strings.TrimSpace(debit2) + ",extra",
		"long":      columns + strings.Repeat("2032/02/15,1,,架空,100,,\r\n2032/02/15,,1,架空,101,,\r\n", 501),
		"invalid":   columns + incoming,
		"stale":     columns + incoming,
	} {
		t.Run(name, func(t *testing.T) {
			dir := sourceFile(t, begin(t), data)
			path := filepath.Join(dir, "smbc.csv")
			if name == "stale" {
				earlier := time.Now().Add(-time.Hour)
				if err := os.Chtimes(path, earlier, earlier); err != nil {
					t.Fatal(err)
				}
			}
			if name == "invalid" {
				file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = file.Write([]byte{0x81}); err != nil {
					t.Fatal(err)
				}
				file.Close()
			}
			if err := os.WriteFile(filepath.Join(dir, "statement.csv"), []byte(sample), 0600); err != nil {
				t.Fatal(err)
			}
			tr := finish(t, dir, "smbc_csv", "invalid_file")
			if tr.CSV != "" || tr.Report.Digest != "" {
				t.Fatal("used fallback")
			}
		})
	}
}
