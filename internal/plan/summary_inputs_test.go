package plan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 4fb2823 の契約枠向け入力と画面の応答を照合する。操作IDは送信しない。
func TestSummaryInputs(t *testing.T) {
	h := sha256.New()
	for _, step := range []string{
		`{"Preview":{"Version":"v","Changes":[{"ID":"a","Limit":42}]}}`,
		`{"DailyPreview":{"Version":"v","BudgetID":"a","Yen":9}}`,
		`{"NewBudgetPreview":{"Version":"v","Rows":[{"Category":"food","Start":"2031-03-15","Mode":"rate","Yen":91}]}}`,
	} {
		c := fresh(t)
		c.Welcomed = true
		c.active = &session{browser: "local", token: "mock", model: "test", expires: time.Now().Add(time.Hour)}
		s := consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-05-14", Anchor: 15, Opening: 400, Budgets: []consult.Budget{{ID: "a", Start: "2031-03-15", End: "2031-04-14", Category: "demo", Mode: "daily", Limit: 123, Spent: 12}}}
		calls := 0
		c.http.Transport = transport(func(r *http.Request) *http.Response {
			calls++
			raw, err := io.ReadAll(r.Body)
			var body struct{ Input []struct{ Content string } }
			if err != nil || json.Unmarshal(raw, &body) != nil || len(body.Input) != 1 {
				t.Fatal("input")
			}
			content := body.Input[0].Content
			if strings.Contains(content, "2031-03-22") {
				t.Fatal("daily rows")
			}
			h.Write([]byte(content))
			if calls == 1 {
				return response(200, delta(step)+done)
			}
			if !strings.Contains(content, "2031-04-14") || !strings.Contains(content, "2031-05-14") {
				t.Fatal("missing end")
			}
			return response(200, delta(`{"Answer":"ok"}`)+done)
		})
		handler := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return consult.NewBook(s) }, c.Next))
		w := visit(handler, "/v1/consult/chat", "local", `{"Question":"demo"}`)
		if w.Code != 200 || calls != 2 || !strings.Contains(w.Body.String(), "2031-03-22") {
			t.Fatal(step, w.Code, calls)
		}
		h.Write(w.Body.Bytes())
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "42ec4152c4fe1b82e63a556cbe4cb0c53e58a73bb05e0a135d7fe28d34dd066e" {
		t.Fatal(got)
	}
}
