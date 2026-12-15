package plan

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const cookie = "kavalan_local"

func setBrowser(w http.ResponseWriter, value string) {
	c := &http.Cookie{Name: cookie, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Value: value}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

type status struct {
	Enabled, Connected, Welcome bool
	Model                       string
}

// Wrap はローカルのHost・Origin確認の内側でのみ使用する。
func (c *Connection) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		browser := ""
		if v, e := r.Cookie(cookie); e == nil {
			browser = v.Value
		}
		reply := func(v any) { w.Header().Set("Content-Type", "application/json"); _ = json.NewEncoder(w).Encode(v) }
		fail := func(e error) {
			code := 503
			if e == errSession {
				code = 401
			} else if e == errQuota {
				code = 429
			}
			w.WriteHeader(code)
		}
		key := r.Header.Get(simulatorHeader)
		if key != "" && (c == nil || r.Method != "POST" || scopeOf(r.URL.Path) == "" || browser != "") {
			fail(errSession)
			return
		}
		if r.URL.Path == "/v1/plan" && r.Method == "GET" && c == nil {
			reply(status{})
			return
		}
		if (r.URL.Path == "/v1/consult/chat" || r.URL.Path == "/v1/facts/extract" || r.URL.Path == "/v1/facts/recurring-extract" || r.URL.Path == "/v1/day/extract" || r.URL.Path == "/v1/day/task-extract") && (r.Header.Get("X-Kavalan-Plan") == "chatgpt") != (c != nil) {
			w.WriteHeader(409)
			return
		}
		if c == nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/plan/simulator/issue", "POST /v1/plan/simulator/issue-facts", "POST /v1/plan/simulator/revoke":
			var scope simulatorScope
			switch r.URL.Path {
			case "/v1/plan/simulator/issue":
				scope = chatScope
			case "/v1/plan/simulator/issue-facts":
				scope = factsScope
			}
			code, e := c.configureSimulator(browser, scope)
			if e != nil {
				fail(e)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			reply(map[string]string{"Code": code})
		case "POST /v1/plan/simulator/connect", "POST /v1/plan/simulator/connect-facts":
			scope := chatScope
			if r.URL.Path == "/v1/plan/simulator/connect-facts" {
				scope = factsScope
			}
			var input struct{ Code string }
			if browser != "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 128)).Decode(&input) != nil {
				fail(errSession)
				return
			}
			token, e := c.redeem(input.Code, scope)
			if e != nil {
				fail(e)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			reply(map[string]string{"Key": token})
		case "POST /v1/plan/start":
			target, b, e := c.begin()
			if e != nil {
				fail(e)
				return
			}
			setBrowser(w, b)
			reply(map[string]string{"URL": target})
		case "GET /auth/callback":
			b, e := c.finish(ctx, r.URL.Query(), browser)
			if e != nil {
				http.Redirect(w, r, "/?plan=failed", 303)
				return
			}
			setBrowser(w, b)
			http.Redirect(w, r, "/", 303)
		case "GET /v1/plan":
			c.mu.Lock()
			ok := c.active != nil && c.active.browser == browser
			welcome := !c.Welcomed
			c.mu.Unlock()
			if !ok {
				reply(status{Enabled: true})
				return
			}
			s, e := c.model(ctx, browser)
			if e != nil {
				fail(e)
				return
			}
			reply(status{true, true, welcome, s.name})
		case "POST /v1/plan/ack":
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.active == nil || c.active.browser != browser {
				fail(errSession)
				return
			}
			v := c.registration
			v.Welcomed = true
			if e := c.save(v, false); e != nil {
				fail(e)
				return
			}
			reply(struct{}{})
		case "POST /v1/plan/stop":
			timeout, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			e := c.signout(timeout, browser)
			setBrowser(w, "")
			reply(map[string]bool{"Revoked": e == nil})
		case "POST /v1/consult/chat", "POST /v1/facts/extract", "POST /v1/facts/recurring-extract", "POST /v1/day/extract", "POST /v1/day/task-extract":
			c.mu.Lock()
			ok := c.active != nil && browser != "" && c.active.browser == browser && c.Welcomed
			if key != "" && c.active != nil && c.Welcomed && c.active.sim.scope == scopeOf(r.URL.Path) && c.active.sim.valid(key) {
				browser = c.active.browser
				ctx = context.WithValue(ctx, simulatorKey{}, key)
				ok = true
			}
			c.mu.Unlock()
			if !ok {
				fail(errSession)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, browserKey{}, browser)))
		default:
			next.ServeHTTP(w, r)
		}
	})
}
