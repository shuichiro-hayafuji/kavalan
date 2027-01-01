//go:build postgreschecks

package main

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
)

func TestDeviceExchange(t *testing.T) {
	const start, end = "2031-03-15", "2031-04-14"
	book, err := consult.NewBook(consult.Snapshot{Version: "trial", Opening: 900, Anchor: 15, Start: start, End: end, Budgets: []consult.Budget{{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 300}}})
	if err != nil {
		t.Fatal(err)
	}
	// 模擬端末だけを自動連携する。APIや認証情報を端末から指定させない。
	var links sync.Map
	app := records(book, nil, nil, connections{plan: func(s *identity.PlanSession) ownerPlan {
		p, _ := links.LoadOrStore(s, plan.NewDeviceTrial())
		return p.(*plan.DeviceTrial)
	}})
	h, sign, err := identity.TestSessions(fixture, app)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(h)
	defer server.Close()
	client := server.Client()
	client.Timeout = 8 * time.Second
	type response struct {
		code   int
		body   string
		cookie *http.Cookie
	}
	post := func(device string, cookie *http.Cookie, path, body string) response {
		r, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/v1/"+path, strings.NewReader(body))
		if err != nil {
			return response{}
		}
		r.Host = fixture.Host
		r.Header.Set("Origin", "https://"+fixture.Host)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Kavalan-Client", device)
		r.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(path, "plan/") || path == "consult/chat" {
			r.Header.Set("X-Kavalan-Plan", "chatgpt")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		res, err := client.Do(r)
		if err != nil {
			return response{}
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.Header.Get("Cache-Control") != "no-store" {
			return response{}
		}
		out := response{code: res.StatusCode, body: string(data)}
		if c := res.Cookies(); len(c) == 1 {
			out.cookie = c[0]
		}
		return out
	}
	login := func(device, presenter string) func(string, string) response {
		challenge := post(device, nil, "login/start", "{}")
		var nonce struct{ Nonce string }
		if json.Unmarshal([]byte(challenge.body), &nonce) != nil || challenge.cookie == nil {
			t.Fatal("challenge")
		}
		token, err := sign(nonce.Nonce, fixture.Subject, presenter)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(token)
		login := post(device, challenge.cookie, "login/finish", string(data))
		if login.code != 204 || login.cookie == nil {
			t.Fatal("login")
		}
		return func(path, body string) response { return post(device, login.cookie, path, body) }
	}
	ios := login("ios", fixture.IOSClient)
	web := login("web", fixture.WebClient)
	var thread struct{ ThreadID string }
	if json.Unmarshal([]byte(ios("threads", "{}").body), &thread) != nil || thread.ThreadID == "" {
		t.Fatal("thread")
	}
	var requestID string
	takeBody := func() string { return `{"RequestID":"` + requestID + `"}` }
	ask := func(send func(string, string) response, rev int) <-chan response {
		requestID = rand.Text()
		data, _ := json.Marshal(map[string]any{"RequestID": requestID, "ThreadID": thread.ThreadID, "Question": "試算", "Revision": rev})
		done := make(chan response, 1)
		go func() { done <- send("consult/chat", string(data)) }()
		return done
	}
	take := func(send func(string, string) response) deviceTask {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for time.Now().Before(until) {
			if res := send("plan/turn", `{"RequestID":"another-unique-question"}`); res.code != 204 || res.body != "" {
				t.Fatal("different question")
			}
			res := send("plan/turn", takeBody())
			if res.code == 204 {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			if strings.Contains(res.body, requestID) {
				t.Fatal("request ID sent to model")
			}
			var task deviceTask
			if res.code != 200 || json.Unmarshal([]byte(res.body), &task) != nil || task.ID == "" || task.Turn.Question != "試算" || task.Instruction == "" {
				t.Fatal("turn", res.code)
			}
			return task
		}
		t.Fatal("no turn")
		return deviceTask{}
	}
	reply := func(id, output, failure string) string {
		data, _ := json.Marshal(map[string]string{"RequestID": requestID, "ID": id, "Output": output, "Failure": failure})
		return string(data)
	}
	done := ask(ios, 0)
	if ios("plan/turn", "{}").code != 400 {
		t.Fatal("missing request ID")
	}
	first := take(ios)
	if web("plan/turn", takeBody()).code != 204 || ios("plan/turn", takeBody()).code != 204 {
		t.Fatal("duplicate delivery")
	}
	if ios("plan/reply", `{"ID":"","Output":"invalid"}`).code != 409 || ios("plan/reply", `{"Token":"unexpected"}`).code != 400 || ios("plan/reply", reply(first.ID, "invalid", "quota")).code != 409 {
		t.Fatal("invalid input")
	}
	preview := reply(first.ID, `{"Preview":{"Version":"trial","Changes":[{"ID":"food","Limit":400}]}}`, "")
	if ios("plan/reply", strings.Replace(preview, requestID, rand.Text(), 1)).code != 409 {
		t.Fatal("other question reply")
	}
	if web("plan/reply", preview).code != 409 || ios("plan/reply", preview).code != 204 || ios("plan/reply", preview).code != 409 {
		t.Fatal("reply isolation")
	}
	second := take(ios)
	if first.ID == second.ID || len(second.Turn.History) != 1 || !strings.Contains(second.Turn.History[0].Result, "Differences") {
		t.Fatal("calculation")
	}
	if ios("plan/reply", reply(second.ID, `{"Answer":"食費の試算を確認しました"}`, "")).code != 204 {
		t.Fatal("answer")
	}
	res := <-done
	var answer consult.Reply
	if res.code != 200 || json.Unmarshal([]byte(res.body), &answer) != nil || answer.Disclosure == nil || answer.Disclosure.Route != "demo" || len(answer.Proposals) != 1 || len(answer.Proposals[0].Result.Differences) != 1 || answer.Proposals[0].Result.Differences[0].Delta != 100 {
		t.Fatal("proposal", res.code)
	}
	if !strings.Contains(answer.Text, "今回の照会と試算の結果です。") || !strings.Contains(answer.Text, "予算変更の試算") || strings.Contains(answer.Text, "食費の試算を確認しました") {
		t.Fatal("expected calculation summary", answer.Text)
	}
	done = ask(web, 1)
	next := take(web)
	if len(next.Turn.Previous) == 0 || web("plan/reply", reply(next.ID, "", "quota")).code != 204 || (<-done).code != 429 || (<-ask(web, 1)).code != 429 {
		t.Fatal("quota")
	}
	done = ask(ios, 1)
	late := take(ios)
	if ios("logout", "{}").code != 204 || (<-done).code != 401 || ios("plan/reply", reply(late.ID, `{"Answer":"late"}`, "")).code != 401 {
		t.Fatal("logout")
	}
	ios = login("ios", fixture.IOSClient)
	if ios("plan/reply", reply(late.ID, `{"Answer":"late"}`, "")).code != 409 {
		t.Fatal("new session")
	}
	done = ask(ios, 1)
	expired := take(ios)
	if ios("plan/reply", reply(expired.ID, "", "unauthorized")).code != 204 || (<-done).code != 401 || (<-ask(ios, 1)).code != 401 || book.Snapshot().Budgets[0].Limit != 300 {
		t.Fatal("expired")
	}
}
