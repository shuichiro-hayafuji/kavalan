package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

const host = "app.example.invalid"
const day = "/v1/day?date=2032-02-15"
const writeDay = `{"Date":"2032-02-15","OperationID":"first","Grams":65000}`

func ownerApp(t *testing.T) (*Sessions, *rsa.PrivateKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	web, err := newGoogle("owner", "web", "web", mockKeys{Key: k})
	if err != nil {
		t.Fatal(err)
	}
	ios, err := newGoogle("owner", "web", "ios", mockKeys{Key: k})
	if err != nil {
		t.Fatal(err)
	}
	b, err := consult.NewBook(consult.Snapshot{Version: "demo", Start: "2032-02-13", End: "2032-02-16", Anchor: 15, Opening: 100})
	if err != nil {
		t.Fatal(err)
	}
	app := consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, nil)
	s, err := NewSessions(host, web, ios, app)
	if err != nil {
		t.Fatal(err)
	}
	return s, k
}

func call(h http.Handler, client, cookie, path, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, "https://"+host+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Kavalan-Client", client)
	if client == "web" && method == "POST" {
		r.Header.Set("Origin", "https://"+host)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func check(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || status >= 400 && w.Body.Len() != 0 {
		t.Fatalf("status %d want %d", w.Code, status)
	}
}
func issued(t *testing.T, w *httptest.ResponseRecorder, life time.Duration) string {
	t.Helper()
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("cookie count")
	}
	c := cookies[0]
	if c.Name != cookieName || c.Value == "" || !c.Secure || !c.HttpOnly || c.Domain != "" || c.Path != "/" || c.SameSite != http.SameSiteStrictMode || c.MaxAge != int(life/time.Second) {
		t.Fatal("cookie attributes")
	}
	return c.Value
}

func attempt(t *testing.T, h http.Handler, k *rsa.PrivateKey, client, subject string) (string, string) {
	t.Helper()
	w := call(h, client, "", "/v1/login/start", "{}")
	check(t, w, 200)
	var data struct{ Nonce string }
	if json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Nonce == "" {
		t.Fatal("nonce")
	}
	now := time.Now()
	token := signed(t, k, map[string]any{"sub": subject, "iss": issuer, "aud": "web", "azp": client, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce": data.Nonce})
	return issued(t, w, attemptLife), `"` + token + `"`
}

func login(t *testing.T, h http.Handler, k *rsa.PrivateKey, client string) string {
	t.Helper()
	cookie, token := attempt(t, h, k, client, "owner")
	check(t, call(h, client, cookie, day, ""), 401)
	w := call(h, client, cookie, "/v1/login/finish", token)
	check(t, w, 204)
	session := issued(t, w, sessionLife)
	if session == cookie {
		t.Fatal("session rotation")
	}
	check(t, call(h, client, cookie, "/v1/login/finish", token), 401)
	check(t, call(h, client, cookie, day, ""), 401)
	return session
}

func TestOwnerAcrossClients(t *testing.T) {
	s, k := ownerApp(t)
	for _, client := range []string{"web", "ios"} {
		check(t, call(s, client, "", "/v1/cashflow", ""), 401)
		check(t, call(s, client, "", "/v1/day", writeDay), 401)
		cookie, token := attempt(t, s, k, client, "other")
		check(t, call(s, client, cookie, "/v1/login/finish", token), 401)
		check(t, call(s, client, cookie, day, ""), 401)
	}
	check(t, call(s, "web", "", "/v1/session", ""), 401)
	web := login(t, s, k, "web")
	status := call(s, "web", web, "/v1/session", "")
	check(t, status, 200)
	var info struct{ RemainingMS int64 }
	if json.Unmarshal(status.Body.Bytes(), &info) != nil || info.RemainingMS <= 0 || info.RemainingMS > sessionLife.Milliseconds() {
		t.Fatal("session lifetime")
	}
	ios := login(t, s, k, "ios")
	// 完了応答を確認できずに再試行しても、既存のセッションを置き換えない。
	retry := call(s, "ios", ios, "/v1/login/start", "{}")
	check(t, retry, http.StatusConflict)
	if len(retry.Result().Cookies()) != 0 {
		t.Fatal("retry replaced the active session")
	}
	check(t, call(s, "ios", ios, "/v1/session", ""), http.StatusOK)
	check(t, call(s, "ios", web, day, ""), 401)
	check(t, call(s, "web", ios, day, ""), 401)
	check(t, call(s, "ios", ios, "/v1/day", writeDay), 200)
	w := call(s, "web", web, day, "")
	check(t, w, 200)
	var d consult.DayView
	if json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Grams != 65000 || d.Revision != 1 {
		t.Fatal("shared day")
	}
	a := call(s, "web", web, "/v1/cashflow", "")
	b := call(s, "ios", ios, "/v1/cashflow", "")
	check(t, a, 200)
	check(t, b, 200)
	if a.Body.Len() == 0 || a.Body.String() != b.Body.String() {
		t.Fatal("shared forecast")
	}
	w = call(s, "web", web, "/v1/logout", "{}")
	check(t, w, 204)
	if cs := w.Result().Cookies(); len(cs) != 1 || cs[0].MaxAge != -1 {
		t.Fatal("logout")
	}
	check(t, call(s, "web", web, "/v1/session", ""), 401)
	denied := call(s, "web", web, day, "")
	check(t, denied, 401)
	if denied.Header().Get("X-Kavalan-Session") != "required" {
		t.Fatal("missing session notice")
	}
	check(t, call(s, "web", web, "/v1/day", writeDay), 401)
	check(t, call(s, "ios", ios, day, ""), 200)
	later := time.Now().Add(sessionLife)
	s.now = func() time.Time { return later }
	check(t, call(s, "ios", ios, day, ""), 401)
	check(t, call(s, "ios", ios, "/v1/day", writeDay), 401)
}

func TestStartBinding(t *testing.T) {
	s, k := ownerApp(t)
	a, token := attempt(t, s, k, "web", "owner")
	b, _ := attempt(t, s, k, "web", "owner")
	check(t, call(s, "web", b, "/v1/login/finish", token), 401)
	check(t, call(s, "ios", a, "/v1/login/finish", token), 401)
	check(t, call(s, "web", a, "/v1/logout", "{}"), 204)
	check(t, call(s, "web", a, "/v1/login/finish", token), 401)
	s.ios.subject = "other"
	if _, err := NewSessions(host, s.web, s.ios, s.next); err != ErrDenied {
		t.Fatal("different owners")
	}
}

func TestSessionRequestBoundary(t *testing.T) {
	s, k := ownerApp(t)
	session := login(t, s, k, "web")
	for _, mode := range []string{"http", "host", "client", "duplicate-client", "origin", "duplicate-origin", "missing-origin", "duplicate-cookie"} {
		t.Run(mode, func(t *testing.T) {
			r := httptest.NewRequest("POST", "https://"+host+"/v1/day", strings.NewReader(writeDay))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Kavalan-Client", "web")
			r.Header.Set("Origin", "https://"+host)
			c := &http.Cookie{Name: cookieName, Value: session}
			r.AddCookie(c)
			status := 403
			switch mode {
			case "http":
				r.TLS = nil
			case "host":
				r.Host = "another.example.invalid"
			case "client":
				r.Header.Del("X-Kavalan-Client")
			case "duplicate-client":
				r.Header.Add("X-Kavalan-Client", "ios")
			case "origin":
				r.Header.Set("Origin", "https://another.example.invalid")
			case "duplicate-origin":
				r.Header.Add("Origin", "https://"+host)
			case "missing-origin":
				r.Header.Del("Origin")
			case "duplicate-cookie":
				r.AddCookie(c)
				status = 401
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			check(t, w, status)
		})
	}
}

type waitKeys struct {
	started, release chan struct{}
	keys             mockKeys
}

func (m waitKeys) RoundTrip(r *http.Request) (*http.Response, error) {
	close(m.started)
	<-m.release
	return m.keys.RoundTrip(r)
}

func TestLogoutWhileChecking(t *testing.T) {
	s, k := ownerApp(t)
	keys := waitKeys{make(chan struct{}), make(chan struct{}), mockKeys{Key: k}}
	var err error
	s.web, err = newGoogle("owner", "web", "web", keys)
	if err != nil {
		t.Fatal(err)
	}
	cookie, token := attempt(t, s, k, "web", "owner")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- call(s, "web", cookie, "/v1/login/finish", token) }()
	select {
	case <-keys.started:
	case <-time.After(3 * time.Second):
		close(keys.release)
		t.Fatal("verification timeout")
	}
	replay := call(s, "web", cookie, "/v1/login/finish", token)
	logout := call(s, "web", cookie, "/v1/logout", "{}")
	close(keys.release)
	check(t, replay, 401)
	check(t, logout, 204)
	w := <-done
	check(t, w, 401)
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("session issued after logout")
	}
}

func TestProxyBoundary(t *testing.T) {
	s, _ := ownerApp(t)
	for _, tc := range []struct {
		proxy  bool
		values []string
		want   int
	}{
		{false, []string{"https"}, 403},
		{true, nil, 403},
		{true, []string{"https", "https"}, 403},
		{true, []string{"http"}, 403},
		{true, []string{"https"}, 401},
	} {
		r := httptest.NewRequest("GET", "http://"+host+"/v1/day?date=2032-02-15", nil)
		r.Header.Set("X-Kavalan-Client", "web")
		for _, value := range tc.values {
			r.Header.Add("X-Forwarded-Proto", value)
		}
		w := httptest.NewRecorder()
		if tc.proxy {
			s.BehindProxy(w, r)
		} else {
			s.ServeHTTP(w, r)
		}
		if w.Code != tc.want {
			t.Fatalf("%+v got %d", tc, w.Code)
		}
	}
}

func TestOwnerLateResponse(t *testing.T) {
	for _, path := range []string{"/v1/day/destinations", "/v1/day/task-options", "/v1/day/microsoft/start", "/v1/cashflow", "/v1/day"} {
		t.Run(path, func(t *testing.T) {
			s, k := ownerApp(t)
			ios := login(t, s, k, "ios")
			web := login(t, s, k, "web")
			s.next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Kavalan-Client") == "ios" {
					check(t, call(s, "ios", ios, "/v1/logout", "{}"), 204)
					if r.Context().Err() == nil {
						t.Error("request still running after logout")
					}
				}
				w.Header().Set("Content-Length", "4")
				_, _ = w.Write([]byte("late"))
			})
			out := call(s, "ios", ios, path, "{}")
			check(t, out, 401)
			if out.Header().Get("X-Kavalan-Session") != "required" || out.Header().Get("Content-Length") != "" {
				t.Fatal("expired response headers")
			}
			other := call(s, "web", web, path, "{}")
			check(t, other, 200)
			if other.Body.String() != "late" {
				t.Fatal("other device affected")
			}
		})
	}
}

func TestOwnerExpiryDuringResponse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, k := ownerApp(t)
		cookie := login(t, s, k, "ios")
		s.next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("first"))
			time.Sleep(sessionLife + time.Second)
			if context.Cause(r.Context()) != ErrDenied {
				t.Fatal("missing expiry")
			}
			if n, err := w.Write([]byte("late")); n != 0 || err == nil {
				t.Fatal("late body")
			}
		})
		out := call(s, "ios", cookie, day, "")
		if out.Code != 200 || out.Body.String() != "first" {
			t.Fatal("unexpected response")
		}
	})
}
