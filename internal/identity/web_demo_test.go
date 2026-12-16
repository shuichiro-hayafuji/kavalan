//go:build ownerdemo

package identity

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// TestOwnerWeb は架空データだけを使う手動試験用。通常の実行ファイルには含めない。
func TestOwnerWeb(t *testing.T) {
	if os.Getenv("KAVALAN_OWNER_DEMO") != "1" {
		t.Skip("手動試験専用")
	}
	const addr = "localhost:18473"
	const origin = "http://" + addr
	s, k := ownerApp(t)
	s.host = addr
	book, err := consult.NewBook(consult.Snapshot{
		Version: "demo", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 10000,
		Budgets: []consult.Budget{{ID: "sample", Category: "テスト用食費", Start: "2032-03-15", End: "2032-04-14", Limit: 3100, Mode: "daily"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/plan", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"Enabled":false}`)) })
	api.Handle("/", consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, nil))
	s.next = api
	if os.Getenv("KAVALAN_SHORT_SESSION") == "1" {
		s.lifetime = 12 * time.Second
	}
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewGray(image.Rect(0, 0, 18, 24))); err != nil {
		t.Fatal(err)
	}
	if _, err := book.SaveDay(consult.DayChange{OperationID: "sample", Date: "2032-03-15", Photo: photo.Bytes()}); err != nil {
		t.Fatal(err)
	}
	backend := httptest.NewTLSServer(s)
	defer backend.Close()
	target, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = backend.Client().Transport
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/mock-account", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Nonce, Account string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&in) != nil || (in.Account != "owner" && in.Account != "other") {
			w.WriteHeader(400)
			return
		}
		now := time.Now()
		token := signed(t, k, map[string]any{"iss": issuer, "sub": in.Account, "aud": "web", "azp": r.Header.Get("X-Kavalan-Client"), "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": in.Nonce})
		_, _ = w.Write([]byte(token))
	})
	mux.Handle("/v1/", proxy)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="ja"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>KAVALAN 認証テスト</title><link rel="stylesheet" href="/owner.css"><div id="root"></div><script src="/owner.js"></script></html>`))
	})
	for _, name := range []string{"owner.css", "owner.js"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "../../web/dist/"+name) })
	}
	server := &http.Server{Addr: "127.0.0.1:18473", ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != addr || (r.Method != "GET" && r.Header.Get("Origin") != origin) || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			w.WriteHeader(403)
			return
		}
		if r.Header.Get("Origin") == origin {
			r.Header.Set("Origin", "https://"+addr)
		}
		mux.ServeHTTP(w, r)
	})}
	if os.Getenv("KAVALAN_SHARED_OWNER") == "1" {
		const iosAddr = "127.0.0.1:18471"
		listener, err := net.Listen("tcp4", iosAddr)
		if err != nil {
			t.Fatal(err)
		}
		ios := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: simulatorBridge(mux, iosAddr, addr)}
		done := make(chan error, 1)
		go func() { done <- ios.Serve(listener) }()
		defer func() {
			_ = ios.Close()
			if err := <-done; err != http.ErrServerClosed {
				t.Error(err)
			}
		}()
	}
	t.Log(origin)
	duration := 10 * time.Minute
	if os.Getenv("KAVALAN_SHORT_SESSION") == "1" {
		duration = 100 * time.Second
	}
	time.AfterFunc(duration, func() { _ = server.Close() })
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		t.Fatal(err)
	}
}

// simulatorBridge は1台のシミュレータ用。実際のセッションCookieは試験サーバー内に留める。
// 端末には試行・セッションごとに異なるローカル試験用の識別子だけを渡す。
func simulatorBridge(next http.Handler, local, backend string) http.Handler {
	const alias = "kavalan_simulator_trial"
	var mu sync.Mutex
	var current *http.Cookie
	var id string
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != local || r.Header.Get("X-Kavalan-Client") != "ios" || (r.Method != "GET" && r.Header.Get("Origin") != "http://"+local) || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+local) {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		in := r.CookiesNamed(alias)
		r.Header.Del("Cookie")
		if len(in) == 1 && in[0].Value == id && current != nil {
			r.AddCookie(current)
		}
		r.Host = backend
		if r.Header.Get("Origin") != "" {
			r.Header.Set("Origin", "https://"+backend)
		}
		recorder := httptest.NewRecorder()
		next.ServeHTTP(recorder, r)
		reply := recorder.Result()
		defer reply.Body.Close()
		for name, values := range reply.Header {
			if name != "Set-Cookie" {
				w.Header()[name] = values
			}
		}
		for _, cookie := range reply.Cookies() {
			if cookie.Name != cookieName {
				continue
			}
			current = nil
			id = ""
			if cookie.Value != "" && cookie.MaxAge >= 0 {
				current = cookie
				hash := sha256.Sum256([]byte(cookie.Value))
				id = hex.EncodeToString(hash[:])
			}
			http.SetCookie(w, &http.Cookie{Name: alias, Path: "/", Value: id, MaxAge: cookie.MaxAge, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		w.WriteHeader(reply.StatusCode)
		_, _ = w.Write(recorder.Body.Bytes())
	})
}

func TestSharedOwnerDay(t *testing.T) {
	s, k := ownerApp(t)
	web := login(t, s, k, "web")
	const local = "127.0.0.1:18471"
	bridge := simulatorBridge(s, local, host)
	var cookie *http.Cookie
	ios := func(path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "https://"+local+path, bytes.NewBufferString(body))
		req.Header.Set("X-Kavalan-Client", "ios")
		req.Header.Set("Origin", "http://"+local)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		out := httptest.NewRecorder()
		bridge.ServeHTTP(out, req)
		check(t, out, want)
		for _, v := range out.Result().Cookies() {
			if v.Name != "kavalan_simulator_trial" || v.Value == web {
				t.Fatal("試験用Cookie以外の応答")
			}
			cookie = v
		}
		return out
	}
	cookie = &http.Cookie{Name: cookieName, Value: web}
	ios(day, "", 401)
	var start struct{ Nonce string }
	if json.Unmarshal(ios("/v1/login/start", "{}", 200).Body.Bytes(), &start) != nil || start.Nonce == "" {
		t.Fatal("nonce")
	}
	trial := cookie
	now := time.Now()
	token := signed(t, k, map[string]any{"iss": issuer, "sub": "owner", "aud": "web", "azp": "ios", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": start.Nonce})
	ios("/v1/login/finish", `"`+token+`"`, 204)
	if trial.Value == cookie.Value {
		t.Fatal("試行後の識別子が変わっていません")
	}
	ios("/v1/day", writeDay, 200)
	w := call(s, "web", web, day, "")
	check(t, w, 200)
	var d consult.DayView
	if json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Grams != 65000 || d.Revision != 1 {
		t.Fatal("端末の保存結果")
	}
	correction := `{"Date":"2032-02-15","OriginalDate":"2032-02-15","Revision":1,"OperationID":"correct","Grams":64250}`
	check(t, call(s, "web", web, "/v1/day", correction), 200)
	ios("/v1/day", `{"Date":"2032-02-15","OriginalDate":"2032-02-15","Revision":1,"OperationID":"stale","Grams":70000}`, 409)
	if json.Unmarshal(ios(day, "", 200).Body.Bytes(), &d) != nil || d.Grams != 64250 || d.Revision != 2 {
		t.Fatal("訂正結果")
	}
	prior := cookie
	ios("/v1/logout", "{}", 204)
	cookie = prior
	ios(day, "", 401)
	check(t, call(s, "web", web, day, ""), 200)
}
