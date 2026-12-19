package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func keyEndpoint(t *testing.T, h http.HandlerFunc) *keySource {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "k-keys-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "keys.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := http.Server{Handler: h}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return localKeys(path)
}

func TestKeySource(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	src := keyEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.Host != "keys.local" || r.RequestURI != "/keys" || r.ContentLength != 0 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Private") != "" {
			t.Error("forwarded request")
			w.WriteHeader(400)
			return
		}
		req, _ := http.NewRequest("GET", certificates, nil)
		res, e := (mockKeys{Key: key}).RoundTrip(req)
		if e != nil {
			t.Error(e)
			return
		}
		defer res.Body.Close()
		io.Copy(w, res.Body)
	})
	req, _ := http.NewRequest("GET", certificates, nil)
	req.Header.Set("Authorization", "fixture")
	req.Header.Set("Cookie", "test=1")
	req.Header.Set("X-Private", "fixture")
	res, err := src.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	for _, url := range []string{certificates + "?other", "http://keys.local/keys", "https://other.example.invalid"} {
		r, _ := http.NewRequest("GET", url, nil)
		if _, e := src.RoundTrip(r); e == nil {
			t.Fatal("url")
		}
	}
	if calls.Load() != 1 {
		t.Fatal("unexpected call")
	}
	for _, presenter := range []string{"web", "ios"} {
		g, e := newGoogle("fixture", "web", presenter, src)
		if e != nil {
			t.Fatal(e)
		}
		nonce, finish := g.Begin()
		now := time.Now()
		raw := signed(t, key, map[string]any{"iss": issuer, "aud": "web", "sub": "fixture", "azp": presenter, "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()})
		if e = finish(t.Context(), raw); e != nil {
			t.Fatal(presenter, e)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("signature checks")
	}
}

func TestKeySourceFailure(t *testing.T) {
	for _, mode := range []string{"redirect", "oversize", "invalid", "timeout", "offline"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			src := keyEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch mode {
				case "redirect":
					http.Redirect(w, r, "https://other.example.invalid", 302)
				case "oversize":
					io.WriteString(w, strings.Repeat(" ", maxKeyBytes)+"{}")
				case "invalid":
					io.WriteString(w, "broken")
				case "timeout":
					<-r.Context().Done()
				}
			})
			if mode == "offline" {
				src = localKeys(filepath.Join(t.TempDir(), "absent"))
			}
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", certificates, nil)
			if _, e := src.RoundTrip(req); e == nil || calls.Load() > 1 {
				t.Fatal(mode)
			}
		})
	}
}

func TestLoginNeedsVerifiedKeys(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	src := keyEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		io.WriteString(w, `{"keys":[]}`)
	})
	g, e := newGoogle("fixture", "web", "ios", src)
	if e != nil {
		t.Fatal(e)
	}
	nonce, finish := g.Begin()
	now := time.Now()
	raw := signed(t, key, map[string]any{"iss": issuer, "aud": "web", "sub": "fixture", "azp": "ios", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()})
	if e = finish(t.Context(), raw); e != ErrDenied || requests.Load() != 1 {
		t.Fatal("unverified key", e)
	}
}

func TestOwnerKeyRotation(t *testing.T) {
	generate := func() *rsa.PrivateKey {
		t.Helper()
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	old, current := generate(), generate()
	var source atomic.Pointer[rsa.PrivateKey]
	endpoint := keyEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
		k := source.Load()
		if k == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		req, _ := http.NewRequest(http.MethodGet, certificates, nil)
		res, err := (mockKeys{Key: k}).RoundTrip(req)
		if err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		defer res.Body.Close()
		io.Copy(w, res.Body)
	})
	for _, client := range []string{"web", "ios"} {
		t.Run(client, func(t *testing.T) {
			g, err := newGoogle("fixture", "web", client, endpoint)
			if err != nil {
				t.Fatal(err)
			}
			check := func(key *rsa.PrivateKey, want error) {
				t.Helper()
				nonce, finish := g.Begin()
				now := time.Now()
				raw := signed(t, key, map[string]any{"iss": issuer, "aud": "web", "sub": "fixture", "azp": client, "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()})
				if got := finish(t.Context(), raw); got != want {
					t.Fatalf("login: got %v, want %v", got, want)
				}
				if got := finish(t.Context(), raw); got != ErrDenied {
					t.Fatal("repeated login")
				}
			}
			source.Store(old)
			check(old, nil)
			// 同じ識別子のまま公開鍵が入れ替わっても、古い署名は受け付けない。
			source.Store(current)
			check(old, ErrDenied)
			check(current, nil)
			source.Store(nil)
			check(current, ErrDenied)
			source.Store(current)
			check(current, nil)
		})
	}
}

func TestMicrosoftKeySource(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	src := keyEndpoint(t, func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/microsoft" || r.Method != "GET" || r.Host != "keys.local" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.ContentLength != 0 {
			t.Error("invalid key request")
			w.WriteHeader(403)
			return
		}
		req, _ := http.NewRequest("GET", certificates, nil)
		res, e := (mockKeys{Key: key}).RoundTrip(req)
		if e != nil {
			t.Error(e)
			return
		}
		defer res.Body.Close()
		io.Copy(w, res.Body)
	})
	m, err := localMicrosoft("app", src)
	if err != nil {
		t.Fatal(err)
	}
	nonce, finish := m.Begin()
	now := time.Now()
	raw := signed(t, key, map[string]any{"iss": consumerIssuer, "tid": consumerTenant, "ver": "2.0", "aud": "app", "sub": "user", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	if sub, err := finish(t.Context(), raw, "fixture"); err != nil || sub != "user" {
		t.Fatal("verification")
	}
}
