//go:build postgreschecks

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

// 23A。単一の本人用APIで端末ごとの模擬接続を使い分け、会話だけを共有する。
func checkDevicePlans(t *testing.T, send func(string, string, int) string, restart func(string, connections), client, route *string, login func(string, string, int)) {
	t.Helper()
	links := map[*identity.PlanSession]ownerPlan{}
	var current *identity.PlanSession
	restart("ios", connections{plan: func(session *identity.PlanSession) ownerPlan {
		current = session
		return links[session]
	}})
	status := func(want bool) *identity.PlanSession {
		t.Helper()
		current = nil
		var result struct{ Enabled, Connected bool }
		if json.Unmarshal([]byte(send("plan", "", 200)), &result) != nil || !result.Enabled || result.Connected != want || current == nil {
			t.Fatal("unexpected link", *client)
		}
		return current
	}
	ios := status(false)
	a := &fixturePlan{active: true}
	links[ios] = a
	status(true)
	var thread struct{ ThreadID string }
	if json.Unmarshal([]byte(send("threads", "{}", 200)), &thread) != nil || thread.ThreadID == "" {
		t.Fatal("thread")
	}
	ask := func(rev, code int) {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"ThreadID": thread.ThreadID, "Question": "今月の食費について相談したい", "Revision": rev})
		*route = "chatgpt"
		send("consult/chat", string(data), code)
		*route = ""
	}
	ask(0, 200)
	*client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	web := status(false)
	if web == ios {
		t.Fatal("shared grant")
	}
	ask(1, 401)
	send("consult/sessions", "", 409)
	*route = "chatgpt"
	send("day/extract", `{"Text":"読書 30分"}`, 401)
	send("day/task-extract", `{"Text":"読書"}`, 401)
	*route = ""
	if len(a.turns) != 1 {
		t.Fatal("used another device")
	}
	b := &fixturePlan{active: true}
	links[web] = b
	status(true)
	if !strings.Contains(send("consult/sessions", "", 200), thread.ThreadID) {
		t.Fatal("missing shared history")
	}
	ask(1, 200)
	if len(b.turns) != 1 || len(b.turns[0].Previous) == 0 {
		t.Fatal("missing previous turn")
	}
	b.quotaAnswer = true
	ask(2, 429)
	if len(a.turns) != 1 || len(b.turns) != 2 {
		t.Fatal("quota fallback")
	}
	b.expire = true
	ask(2, 401)
	status(false)
	*client = "ios"
	status(true)
	ask(2, 200)
	if len(a.turns) != 2 || len(b.turns) != 3 {
		t.Fatal("automatic fallback")
	}
	// 同じ端末種別で再ログインしても、旧セッションの接続を再利用しない。
	send("logout", "{}", 204)
	login(fixture.Subject, fixture.IOSClient, 204)
	next := status(false)
	if next == ios || next == web {
		t.Fatal("reused session")
	}
	ask(3, 401)
	candidates := &candidateFixture{grant: 7}
	links[next] = candidates
	*route = "chatgpt"
	send("day/extract", `{"Text":"読書 30分"}`, 200)
	send("day/task-extract", `{"Text":"読書"}`, 200)
	*route = ""
	if candidates.calls != 2 || len(a.turns) != 2 || len(b.turns) != 3 {
		t.Fatal("wrong device")
	}
}
