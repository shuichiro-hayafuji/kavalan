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

func TestBudgetContextAcrossPeriods(t *testing.T) {
	b, e := consult.NewBook(sample())
	if e != nil {
		t.Fatal(e)
	}
	var thread consult.Thread
	for i, q := range []string{"食費はそのまま、4月15日からの交際費を14800円に", "15000円なら？", "食費と交際費を12000円に", "13000円", "5月の交際費を13000円に", "4月31日の交際費を13000円に", "食費は維持して15000円"} {
		r, e := thread.Discuss(t.Context(), b.Snapshot(), uint64(i), q, simulate)
		if e != nil {
			t.Fatal(e)
		}
		if i >= 2 {
			if len(r.Proposals) != 0 {
				t.Fatal("ambiguous", i)
			}
			continue
		}
		if len(r.Proposals) != 1 {
			t.Fatal(i, r.Text)
		}
		d := r.Proposals[0].Result.Differences
		if len(d) != 1 || d[0].Category != "交際費" || d[0].Start != "2032-04-15" || d[0].After != int64(14800+200*i) || !strings.Contains(r.Text, "2032-04-15") {
			t.Fatal(i, d)
		}
	}
}

func TestBudgetPreviewRespectsPeriod(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		question, start string
		gap             bool
	}{
		{"3月15日からの交際費を21000円に", "2032-03-15", true},
		{"5月15日からの交際費を14800円に", "2032-05-15", false},
		{"8月15日からの交際費を50000円に", "2032-08-15", true},
	} {
		r, e := s.Discuss(t.Context(), tc.question, simulate)
		if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].Start != tc.start || strings.Contains(r.Text, "マイナスになる日があります") != tc.gap {
			t.Fatal(tc, r.Text, e)
		}
	}
	for _, q := range []string{"副業はいつ必要？", "副業はいつから必要", "副業はいつまでにいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Funding) != 1 || r.Funding[0].Current.Total != 5200 || len(r.Proposals) != 0 {
			t.Fatal(q, e)
		}
	}
}
