package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func TestWeeklyIntegration(t *testing.T) {
	h := server()
	send := func(path string, in any, out any, status int) {
		t.Helper()
		body, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "http://"+addr+"/v1/"+path, bytes.NewReader(body))
		r.Header.Set("Origin", "http://"+addr)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		if out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatal(path)
		}
	}
	var d struct {
		Key     string
		Preview msgraph.Preview
	}
	send("day/preview", dayInput{Day: dayplan.Day{Date: "2032-03-15", Free: []dayplan.Slot{{Start: 540, End: 660}}, Activities: []dayplan.Activity{
		{Title: "読書", Priority: dayplan.Medium}, {Title: "散歩", Priority: dayplan.Low},
	}}}, &d, 200)
	send("day/confirm", dayInput{Key: d.Key, Digest: d.Preview.Digest}, nil, 200)
	send("day/missed", dayInput{Key: d.Key, ID: d.Preview.Review.Events[1].ID, Missed: true}, nil, 200)
	var v weeklyView
	send("week/review", map[string]string{"Date": "2032-03-21"}, &v, 200)
	if v.Planned != 2 || v.Missed != 1 || v.Plans != nil || v.Start != "2032-03-15" {
		t.Fatal(v)
	}
	send("week/review", map[string]string{"Date": "2032-03-21", "Detail": "plans"}, &v, 200)
	if len(v.Plans) != 2 || v.Plans[0].Missed || !v.Plans[1].Missed || v.Measurements != nil {
		t.Fatal(v)
	}
	req := map[string]string{"Date": "2032-03-21", "Reflection": "メモ", "OperationID": "week"}
	send("week/review", req, nil, 400)
	send("week/reflection", req, &v, 200)
	if v.Reflection != "メモ" {
		t.Fatal(v)
	}
	send("week/review", map[string]string{"Date": "2032-03-22"}, &v, 200)
	if v.Planned != 0 || v.Reflection != "" {
		t.Fatal(v)
	}
}

func TestWeeklySaveFailure(t *testing.T) {
	primary, backup := t.TempDir(), t.TempDir()
	for _, dir := range []string{primary, backup} {
		if e := os.Chmod(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	b, e := consult.OpenLocalBook(primary, backup, sample())
	if e != nil {
		t.Fatal(e)
	}
	q, _, _ := msgraph.NewDemo()
	h := weeklyHandler(b, q)
	send := func(id string, want int) {
		t.Helper()
		data, _ := json.Marshal(map[string]string{"Date": "2032-03-17", "Reflection": "テスト", "OperationID": id})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/week/reflection", bytes.NewReader(data)))
		if w.Code != want {
			t.Fatalf("status %d want %d", w.Code, want)
		}
	}
	send("", 422)
	if e := os.Rename(backup, filepath.Join(t.TempDir(), "offline")); e != nil {
		t.Fatal(e)
	}
	send("week", 503)
	week, e := b.Week("2032-03-17", "")
	if e != nil || week.Reflection != "" || week.Revision != 0 {
		t.Fatal(e, week)
	}
}
