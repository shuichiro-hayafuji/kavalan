package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestOpeningBalance(t *testing.T) {
	for _, storage := range []demoStorage{{}, {t.TempDir(), t.TempDir(), ""}, {t.TempDir(), t.TempDir(), t.TempDir()}} {
		for _, dir := range []string{storage.primary, storage.backup, storage.witness} {
			if dir != "" {
				if err := os.Chmod(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
		}
		book, err := storage.open(nil)
		if err != nil || book != nil {
			t.Fatal(err)
		}
		h := startHandler(book, storage, nil, addr)
		send := func(path string, input any, code int, out any) {
			t.Helper()
			data, _ := json.Marshal(input)
			method := "GET"
			if input != nil {
				method = "POST"
			}
			r := httptest.NewRequest(method, "http://"+addr+"/v1/"+path, bytes.NewReader(data))
			r.Header.Set("Origin", "http://"+addr)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != code || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
				t.Fatal(path, w.Code, w.Body.String())
			}
		}
		var st setupStatus
		send("setup", nil, 200, &st)
		if st.Ready || st.Persistent != (storage.primary != "") {
			t.Fatal(st)
		}
		send("cashflow", nil, 409, nil)
		send("threads", struct{}{}, 409, nil)
		send("setup", map[string]any{"Balance": map[string]any{"AsOf": "2032-02-29T09:12:00+09:00", "Source": "test"}}, 422, nil)
		n := int64(-511)
		input := openingRequest{Balance: &consult.Balance{Yen: &n, AsOf: "2032-02-29T09:12:00+09:00", Source: " 見本 "}}
		send("setup", input, 200, &st)
		if st.ReviewID == "" || st.Start != "2032-02-29" || st.End != "2032-08-14" || st.Balance.Source != "見本" {
			t.Fatal(st)
		}
		old := st.ReviewID
		n = 0
		send("setup", input, 200, &st)
		if st.Ready || *st.Balance.Yen != 0 {
			t.Fatal(st)
		}
		if b, e := storage.open(nil); b != nil || e != nil {
			t.Fatal("確認前の保存", e)
		}
		send("setup", openingRequest{ReviewID: old}, 409, nil)
		confirm := openingRequest{ReviewID: st.ReviewID}
		send("setup", confirm, 200, &st)
		if !st.Ready {
			t.Fatal(st)
		}
		check := func() {
			send("setup", confirm, 409, nil)
			var o consult.Overview
			send("cashflow", nil, 200, &o)
			if o.InputNotice == nil || !o.InputNotice.BalanceOnly || len(o.Budgets) != 0 || len(o.Entries) != 0 || len(o.BudgetGaps) != 1 || len(o.Planned.Periods) != 6 || o.Planned.Days[0].Date != "2032-02-29" || *o.Balance.Yen != 0 || o.Balance.Source != "見本" || o.Balance.AsOf != input.Balance.AsOf {
				t.Fatal(o.Balance, len(o.Entries), len(o.Planned.Periods))
			}
			var l consult.Ledger
			send("purchases", nil, 200, &l)
			if len(l.Periods) != 6 || l.Periods[0].Start != "2032-02-15" || len(l.Payments) != 0 {
				t.Fatal(l)
			}
		}
		check()
		if storage.primary != "" {
			b, e := storage.open(nil)
			if b == nil || e != nil {
				t.Fatal(e)
			}
			h = startHandler(b, storage, nil, addr)
			check()
		}
		var before consult.Overview
		send("cashflow", nil, 200, &before)
		row := func(id string, amount int64) consult.Candidate {
			return consult.Candidate{Select: true, Fact: consult.Fact{ID: id, Category: id, Date: "2032-03-02", Confidence: "estimated", Yen: &amount}, Evidence: consult.Evidence{Source: "test"}}
		}
		req := consult.Intake{Version: before.Version, Rows: []consult.Candidate{row("income", 23), row("expense", -12)}}
		var preview consult.Review
		send("facts/review", req, 200, &preview)
		check()
		send("facts/confirm", consult.ConfirmImport{ID: preview.ID, Version: before.Version, OperationID: preview.ID}, 200, nil)
		var after consult.Overview
		send("cashflow", nil, 200, &after)
		nudge := after.InputNotice
		if nudge == nil || nudge.BalanceOnly || nudge.CheckFacts || !nudge.CheckBudgets || after.Planned.Days[2].Closing != 11 {
			t.Fatal(nudge, after.Planned.Days[2])
		}
	}
}

func TestOpeningBoundary(t *testing.T) {
	n := int64(-109)
	for _, tc := range []struct{ date, first, last string }{
		{"2032-01-14T23:59:00+09:00", "2031-12-15", "2032-06-14"},
		{"2032-01-15T00:00:00+09:00", "2032-01-15", "2032-07-14"},
		{"2032-12-31T19:50:00+09:00", "2032-12-15", "2033-06-14"},
	} {
		s, e := openingSnapshot(consult.Balance{Yen: &n, AsOf: tc.date, Source: "test"})
		if e != nil || s.Start != tc.first || s.End != tc.last || s.ForecastStart != tc.date[:10] {
			t.Fatal(s, e)
		}
		flow, e := s.Cashflow()
		if e != nil || len(flow.Required.Periods) != 6 || flow.Required.Days[0].Closing != n || flow.Required.Days[0].Date != s.ForecastStart {
			t.Fatal(e, tc)
		}
	}
	for _, date := range []string{"2031-02-29T10:00:00+09:00", "2032-01-15T00:00:00Z", "2032-01-15", ""} {
		if _, e := openingSnapshot(consult.Balance{Yen: &n, AsOf: date, Source: "test"}); e == nil {
			t.Fatal(date)
		}
	}
}

func TestOpeningDamagedStorage(t *testing.T) {
	d := demoStorage{t.TempDir(), t.TempDir(), t.TempDir()}
	for _, dir := range []string{d.primary, d.backup, d.witness} {
		if e := os.Chmod(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.WriteFile(d.witness+"/unexpected", []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if b, e := d.open(nil); e == nil || b != nil {
		t.Fatal("照合先が壊れたまま開始")
	}
	for _, dir := range []string{d.primary, d.backup} {
		if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
			t.Fatal("初期化されました", e)
		}
	}
}

func TestOpeningConfirmOnce(t *testing.T) {
	h := startHandler(nil, demoStorage{}, nil, addr)
	post := func(data []byte, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+addr+"/v1/setup", bytes.NewReader(data))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const origin = "http://" + addr
	input := []byte(`{"Balance":{"AsOf":"2032-01-15T09:25:00+09:00","Yen":31,"Source":"sample"}}`)
	if post(input, "").Code != 403 || post(append(input, []byte("{}")...), origin).Code != 400 {
		t.Fatal("入力の検証")
	}
	var preview setupStatus
	w := post(input, origin)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preview) != nil || preview.ReviewID == "" {
		t.Fatal(w)
	}
	data, _ := json.Marshal(openingRequest{ReviewID: preview.ReviewID})
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- post(data, origin).Code }()
	}
	a, b := <-codes, <-codes
	if !(a == 200 && b == 409 || b == 200 && a == 409) {
		t.Fatal(a, b)
	}
}
