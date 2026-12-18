package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/input"
)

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
		h := Task(func(_ context.Context, lines []string) (string, error) {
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
			var q input.TaskQuote
			if json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Intent != v.intent {
				t.Fatal(q)
			}
		}
	}
}
