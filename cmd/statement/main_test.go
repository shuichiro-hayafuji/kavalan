package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/statement"
)

const sample = "kind,source,id,date,yen,category,confidence,included\nbank,alpha,ref,2032-02-15,97,架空,confirmed,false\n"

func begin(t *testing.T) string {
	t.Helper()
	return beginRange(t, "2032-02-14", "2032-02-16")
}
func beginRange(t *testing.T, from, through string) string {
	t.Helper()
	var b bytes.Buffer
	if run([]string{"begin", t.TempDir(), "smbc", "alpha", from, through}, &b) != nil {
		t.Fatal("begin")
	}
	return strings.TrimSpace(b.String())
}
func finish(t *testing.T, dir, signal, want string) statement.Transfer {
	t.Helper()
	err := run([]string{"finish", dir, signal}, io.Discard)
	if (err != nil) != (want == "invalid_file") {
		t.Fatal(err)
	}
	data, e := os.ReadFile(filepath.Join(dir, "result.statement"))
	var tr statement.Transfer
	if e != nil || json.Unmarshal(data, &tr) != nil || !tr.Valid(time.Now()) || tr.Report.Outcome != want {
		t.Fatal("result", e, want)
	}
	if run([]string{"finish", dir, "locked"}, io.Discard) == nil {
		t.Fatal("overwrite")
	}
	return tr
}
func TestStopped(t *testing.T) {
	for _, signal := range []string{"locked", "auth_required", "auth_failed", "save_failed", "missing", "empty", "old", "link", "large", "future", "partial"} {
		t.Run(signal, func(t *testing.T) {
			dir := begin(t)
			path := filepath.Join(dir, "statement.csv")
			data := sample
			if signal == "empty" {
				data = ""
			}
			if signal == "large" {
				data = strings.Repeat("a", 256*1024+1)
			}
			if signal == "partial" {
				path += ".crdownload"
			}
			if signal != "missing" && signal != "link" {
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			switch signal {
			case "locked", "auth_required", "auth_failed", "save_failed":
				if finish(t, dir, signal, signal).CSV != "" {
					t.Fatal("exposed")
				}
				return
			case "link":
				if err := os.Symlink(filepath.Join(dir, "run.json"), path); err != nil {
					t.Fatal(err)
				}
			case "old", "future":
				stamp := time.Now().Add(-time.Hour)
				if signal == "future" {
					stamp = time.Now().Add(time.Hour)
				}
				if err := os.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			finish(t, dir, "saved", "invalid_file")
		})
	}
}
func handoff(t *testing.T) (*consult.Book, func(string, any, any, int), func(statement.Transfer, int) *consult.CSVReview) {
	t.Helper()
	b, err := consult.NewBook(consult.Snapshot{Version: "v1", Start: "2032-02-13", End: "2032-02-16", Anchor: 15, Opening: 200})
	if err != nil {
		t.Fatal(err)
	}
	app := consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, nil)
	post := func(path string, input, out any, code int) {
		t.Helper()
		data, _ := json.Marshal(input)
		req := httptest.NewRequest("POST", "/v1/facts/"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != code || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	preview := func(tr statement.Transfer, code int) *consult.CSVReview {
		t.Helper()
		var result struct{ Batch *consult.CSVReview }
		post("statement", map[string]any{"Version": b.Snapshot().Version, "Transfer": tr}, &result, code)
		return result.Batch
	}
	return b, post, preview
}

func TestHandoff(t *testing.T) {
	b, post, preview := handoff(t)
	if preview(finish(t, begin(t), "locked", "locked"), 200) != nil {
		t.Fatal("unexpected batch")
	}
	dir := begin(t)
	if err := os.WriteFile(filepath.Join(dir, "statement.csv"), []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	tr := finish(t, dir, "saved", "saved")
	for _, change := range []func(*statement.Transfer){
		func(v *statement.Transfer) { v.Report.Alias = "beta" },
		func(v *statement.Transfer) { v.Report.Service = "amex" },
		func(v *statement.Transfer) { v.Report.From = "2032-02-16" },
		func(v *statement.Transfer) { v.Report.Digest = "bad" },
		func(v *statement.Transfer) { v.Report.Outcome = "locked" },
		func(v *statement.Transfer) { v.Report.Saved = nil },
	} {
		bad := tr
		change(&bad)
		preview(bad, 422)
	}
	batch := preview(tr, 200)
	if batch == nil || len(batch.Rows) != 1 || batch.Rows[0].Candidate.Select || batch.Income != 97 || batch.Expense != 0 || batch.Rows[0].Status != "new" {
		t.Fatal(batch)
	}
	c := batch.Rows[0].Candidate
	c.Select = true
	var review consult.Review
	post("review", consult.Intake{Version: batch.Version, Rows: []consult.Candidate{c}}, &review, 200)
	if review.ID == "" || len(b.Snapshot().Facts) != 0 {
		t.Fatal("premature import")
	}
	var result consult.Imported
	post("confirm", consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "demo"}, &result, 200)
	if result.Count != 1 || len(b.Snapshot().Facts) != 1 || *b.Snapshot().Facts[0].Yen != 97 || preview(tr, 200).Rows[0].Status != "registered" {
		t.Fatal("replay")
	}
}
