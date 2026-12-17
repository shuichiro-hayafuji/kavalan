//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
)

func checkPlanLimits(t *testing.T, send func(string, string, int) string, restart func(string, ownerPlan)) {
	t.Helper()
	for _, device := range []string{"ios", "web"} {
		provider := &plan.OwnerTrial{}
		restart(device, provider)
		check := func(path, body string, code int) string {
			t.Helper()
			raw := send(path, body, code)
			if strings.Contains(raw, "trial-access-only") || strings.Contains(raw, "trial-error-only") {
				t.Fatal("provider details exposed")
			}
			return raw
		}
		connected := func(want bool) {
			t.Helper()
			var v struct{ Enabled, Connected bool }
			if json.Unmarshal([]byte(check("plan", "", 200)), &v) != nil || !v.Enabled || v.Connected != want {
				t.Fatal("unexpected link", device)
			}
		}
		connected(false)
		var thread struct{ ThreadID string }
		if json.Unmarshal([]byte(check("threads", "{}", 200)), &thread) != nil || thread.ThreadID == "" {
			t.Fatal("thread")
		}
		data, _ := json.Marshal(map[string]any{"ThreadID": thread.ThreadID, "Question": "週末の過ごし方を相談したい", "Revision": 0})
		ask := func(status int) { t.Helper(); check("consult/chat", string(data), status) }
		ask(401)
		provider.Link()
		provider.Status = 200
		ask(200)
		data, _ = json.Marshal(map[string]any{"ThreadID": thread.ThreadID, "Question": "週末の過ごし方を相談したい", "Revision": 1})
		for _, status := range []int{401, 403, 429} {
			if provider.Grant() == 0 {
				provider.Link()
			}
			connected(true)
			provider.Status = status
			before := provider.Calls
			want := 401
			if status == 429 {
				want = 429
			}
			ask(want)
			connected(status == 429)
			ask(want)
			if provider.Calls != before+1 {
				t.Fatal("unexpected retries", device, status, provider.Calls-before)
			}
			check("cashflow", "", 200)
		}
		// 再起動で推論の認可を失っても、本人の手入力と相談の再開は可能。
		provider = &plan.OwnerTrial{Status: 200}
		restart(device, provider)
		connected(false)
		ask(401)
		date := "2032-02-23"
		if device == "web" {
			date = "2032-02-24"
		}
		var day struct{ Revision int }
		if json.Unmarshal([]byte(check("day?date="+date, "", 200)), &day) != nil {
			t.Fatal("day")
		}
		change, _ := json.Marshal(map[string]any{"OperationID": "manual-" + device, "Date": date, "Revision": day.Revision, "Grams": 53000})
		check("day", string(change), 200)
		provider.Link()
		connected(true)
		ask(200)
		if provider.Calls != 1 || !strings.Contains(check("consult/sessions", "", 200), thread.ThreadID) {
			t.Fatal("could not resume", device)
		}
	}
}
