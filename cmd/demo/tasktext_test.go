package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalTaskIntent(t *testing.T) {
	for _, v := range []struct{ line, intent, title, due string }{
		{"開発タスク", "task", "開発タスク", ""},
		{"読書 期限12032-03-19", "clarify", "", ""},
		{"牛乳を買う", "task", "牛乳を買う", ""},
		{"資料整理をタスクに追加して", "task", "資料整理", ""},
		{"読書 期限なし", "task", "読書", ""},
		{"資料整理 期限2032年3月18日", "task", "資料整理", "2032-03-18"},
		{"散歩 期限２０３２年２月２９日", "task", "散歩", "2032-02-29"},
		{"資料整理を予定に入れて", "schedule", "", ""},
		{"10:30から読書", "schedule", "", ""},
		{"散歩 期限2031年2月29日", "clarify", "", ""},
		{"明日までに読書", "clarify", "", ""},
		{"読書 期限3月18日", "clarify", "", ""},
		{"読書を登録しないで", "clarify", "", ""},
		{"読書 期限2032年3月18日か2032年3月19日", "clarify", "", ""},
	} {
		got := checkTask(v.line, localTask(v.line))
		if got != (taskQuote{v.intent, v.title, v.due}) {
			t.Errorf("%s: %+v", v.line, got)
		}
	}
}
func TestTaskExtract(t *testing.T) {
	for _, v := range []struct {
		output, intent string
		status         int
	}{
		{`{"Intent":"task","Title":"資料整理","Due":"2032年3月18日"}`, "task", 200},
		{`{"Intent":"task","Title":"資料整理","Due":""}`, "clarify", 200},
		{`{"Intent":"task","Title":"資料整理","Due":"2032年3月19日"}`, "clarify", 200},
		{`{"Intent":"task","Title":"電車","Due":"2032年3月18日"}`, "clarify", 200},
		{`{"Intent":"task","Title":"資料整理","Due":"2032年3月18日","Delete":true}`, "", 502},
	} {
		h := taskText(func(_ context.Context, lines []string) (string, error) {
			if len(lines) != 1 || lines[0] != "資料整理 期限2032年3月18日" {
				t.Fatal("prompt")
			}
			return v.output, nil
		})
		r := httptest.NewRequest("POST", "/v1/day/task-extract", strings.NewReader(`{"Text":"資料整理 期限2032年3月18日"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != v.status {
			t.Fatal(w.Code)
		}
		if w.Code == 200 {
			var q taskQuote
			if json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Intent != v.intent {
				t.Fatal(q)
			}
		}
	}
}
