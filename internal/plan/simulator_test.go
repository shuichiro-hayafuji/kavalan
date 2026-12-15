package plan

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestSimulatorChat(t *testing.T) {
	c := fresh(t)
	c.active = &session{browser: "authenticated", token: "mock-token", model: "test", expires: time.Now().Add(time.Hour)}
	b, err := consult.NewBook(consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-04-14", Anchor: 15, Opening: 900})
	if err != nil {
		t.Fatal(err)
	}
	h := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	const base = "/v1/plan/simulator/"
	const issue = base + "issue"
	if visit(h, issue, "authenticated", "{}").Code != 401 {
		t.Fatal("welcome required")
	}
	c.Welcomed = true
	if visit(h, issue, "other", "{}").Code != 401 {
		t.Fatal("wrong browser")
	}
	w := visit(h, issue, "authenticated", "{}")
	var v struct{ Code, Key string }
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Code) != 8 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("issue")
	}
	input := w.Body.String()
	w = visit(h, base+"connect", "", input)
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Key) < 32 || len(w.Result().Cookies()) != 0 || visit(h, base+"connect", "", input).Code != 401 {
		t.Fatal("single use")
	}
	send := func(path string) int {
		r := httptest.NewRequest("POST", "/v1/"+path, strings.NewReader(`{"Question":"demo"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Kavalan-Plan", "chatgpt")
		r.Header.Set(simulatorHeader, v.Key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, path := range []string{"facts/extract", "facts/recurring-extract", "day/extract", "confirm", "plan/ack", "plan/stop", "plan/simulator/issue"} {
		if send(path) != 401 {
			t.Fatal(path)
		}
	}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls++
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), v.Key) || r.Header.Get(simulatorHeader) != "" || r.Header.Get("Authorization") != "Bearer mock-token" {
			t.Error("unexpected credentials")
		}
		if calls == 2 {
			if visit(h, base+"revoke", "authenticated", "{}").Code != 200 {
				t.Error("revoke")
			}
		}
		if calls == 2 {
			return response(200, delta(`{"Query":{"Kind":"budgets","Start":"2031-03-15","End":"2031-03-15"}}`)+done)
		}
		return response(200, delta(`{"Answer":"ok"}`)+done)
	})
	if send("consult/chat") != 200 || calls != 1 {
		t.Fatal("chat")
	}
	if send("consult/chat") == 200 || calls != 2 || send("consult/chat") != 401 {
		t.Fatal("revoked during chat", calls)
	}
	if visit(h, "/v1/consult/chat", "authenticated", `{"Question":"demo"}`).Code != 200 {
		t.Fatal("browser lost")
	}
}

func TestSimulatorExpiry(t *testing.T) {
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "owner"}
	code, _ := c.configureSimulator("owner", true)
	for range 5 {
		c.redeem("wrong")
	}
	if _, err := c.redeem(code); err == nil {
		t.Fatal("too many attempts")
	}
	code, _ = c.configureSimulator("owner", true)
	c.active.sim.until = time.Now()
	if _, err := c.redeem(code); err == nil {
		t.Fatal("expired code")
	}
	code, _ = c.configureSimulator("owner", true)
	key, err := c.redeem(code)
	if err != nil || !c.active.sim.valid(key) {
		t.Fatal("missing grant")
	}
	c.active.sim.until = time.Now()
	if c.active.sim.valid(key) {
		t.Fatal("expired grant")
	}
	code, _ = c.configureSimulator("owner", true)
	key, _ = c.redeem(code)
	c.configureSimulator("owner", true)
	if c.active.sim.valid(key) {
		t.Fatal("replaced grant")
	}
}
