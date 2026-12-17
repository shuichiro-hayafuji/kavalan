//go:build uichecks

package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUIWebPeriods(t *testing.T) {
	// iPhoneの期間別画面と同じ架空の家計でReactの表示を照合する。
	s := uiBook(t, "testCashPeriods").Snapshot()
	before, err := s.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	amount := int64(-1)
	for i, f := range s.Facts {
		if f.ID == "missing-final" {
			s.Facts[i].Yen = &amount
			s.Facts[i].Confidence = "estimated"
		}
	}
	after, err := s.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal([]any{before, after})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "periods.cjs")
	build := exec.Command("./node_modules/.bin/esbuild", "periods.test.jsx", "--bundle", "--jsx=automatic", "--platform=node", "--define:KAVALAN_DEMO=false", "--outfile="+path)
	build.Dir = "../../web"
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	run := exec.Command("node", path)
	run.Stdin = bytes.NewReader(payload)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
