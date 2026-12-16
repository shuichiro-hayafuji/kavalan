//go:build ownerdemo

package identity

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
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
		token := signed(t, k, map[string]any{"iss": issuer, "sub": in.Account, "aud": "web", "azp": "web", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": in.Nonce})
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
