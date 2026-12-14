package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestDemoFlow(t *testing.T) {
	h := server()
	send := func(path string, body any, result any) {
		t.Helper()
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", "http://"+addr+"/v1/"+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+addr)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), result) != nil {
			t.Fatal(w)
		}
	}
	var thread struct{ ThreadID string }
	send("threads", struct{}{}, &thread)
	var reply consult.Reply
	for i, q := range []string{"交際費を14,800円にしたら？", "15000円"} {
		send("consult/chat", map[string]any{"Question": q, "ThreadID": thread.ThreadID, "Revision": i}, &reply)
		if len(reply.Proposals) != 1 || reply.Proposals[0].Result.Current.Forecast.Periods[0].MaxGap != 5200 {
			t.Fatal(reply)
		}
	}
	var a consult.Adoption
	send("confirm", consult.Choice{ThreadID: thread.ThreadID, Version: reply.Version, Revision: reply.Revision, Number: 1, OperationID: "sample"}, &a)
	if len(a.Differences) != 1 || a.Differences[0].After != 15000 || a.Current.Forecast.Days[30].Closing != 1500 {
		t.Fatal(a)
	}
}

func TestLocalOnly(t *testing.T) {
	h := server()
	for _, host := range []string{addr, "other.invalid"} {
		req := httptest.NewRequest("POST", "http://"+host+"/v1/threads", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if host != addr {
			req.Header.Set("Origin", "http://"+addr)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatal(w)
		}
	}
}

func TestSixPeriods(t *testing.T) {
	data, err := sample().Cashflow()
	if err != nil || len(data.Planned.Periods) != 6 || len(data.Planned.Days) != 184 {
		t.Fatal(err, len(data.Planned.Days))
	}
	var need int64
	for _, d := range data.Planned.Days {
		need += d.Additional
	}
	if need != 5200 || data.Planned.Periods[0].FirstGap != "2032-04-10" || data.Required.Periods[0].MaxGap != 0 {
		t.Fatal(data.Planned.Periods)
	}
	if data.Planned.Excluded["fact/pending"] != "日付未確認" {
		t.Fatal(data.Planned.Excluded)
	}
}
