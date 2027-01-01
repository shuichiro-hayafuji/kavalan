package keyfeed

import (
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity/internal/testoidc"
)

type upstream func(*http.Request) (*http.Response, error)

func (u upstream) RoundTrip(r *http.Request) (*http.Response, error) { return u(r) }

func fixture(t *testing.T) string {
	t.Helper()
	k, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("GET", URL, nil)
	res, e := (testoidc.Keys{Key: k}).RoundTrip(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(res.Body)
	if e != nil {
		t.Fatal(e)
	}
	return string(raw)
}
func reply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Cache-Control": {"public, max-age=60"}}, Body: io.NopCloser(strings.NewReader(body))}
}
func request() *http.Request {
	req := httptest.NewRequest("GET", "/keys", nil)
	req.Host = "keys.local"
	return req
}
func TestGoogleOnly(t *testing.T) {
	f, ok := Handler(true).(*feed)
	if !ok {
		t.Fatal("Google専用の配信設定が必要です")
	}
	body := fixture(t)
	f.client.Transport = upstream(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != URL {
			t.Fatal("想定外の公開鍵取得先")
		}
		return reply(body), nil
	})
	for _, path := range []string{MicrosoftPath, "/keys", MicrosoftPath} {
		req := request()
		req.RequestURI, req.URL.Path = path, path
		w := httptest.NewRecorder()
		f.ServeHTTP(w, req)
		want := http.StatusForbidden
		if path == "/keys" {
			want = http.StatusOK
		}
		if w.Code != want {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}

func TestPublicFeed(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	body := fixture(t)
	calls := 0
	status := 200
	f := newFeed(upstream(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != URL || r.Method != "GET" || r.Body != nil || len(r.Header) != 0 {
			t.Error("unexpected upstream request")
		}
		res := reply(body)
		res.StatusCode = status
		res.Header.Set("Age", "10")
		res.Header.Set("Location", "https://other.invalid/")
		return res, nil
	}), func() time.Time { return now })
	for _, mutate := range []func(*http.Request){
		func(r *http.Request) { r.Host = "other" },
		func(r *http.Request) { r.RequestURI += "/extra" },
		func(r *http.Request) { r.RequestURI += "?q=1" },
		func(r *http.Request) { r.Method = "POST" },
		func(r *http.Request) { r.ContentLength = 3 },
		func(r *http.Request) { r.Header.Set("Authorization", "fixture") },
		func(r *http.Request) { r.Header.Set("Cookie", "fixture") },
	} {
		r := request()
		mutate(r)
		w := httptest.NewRecorder()
		f.ServeHTTP(w, r)
		if w.Code != 403 || calls != 0 {
			t.Fatal("request not blocked")
		}
	}
	check := func(code, count int) string {
		t.Helper()
		r := request()
		r.Header.Set("X-Private", "fixture")
		w := httptest.NewRecorder()
		f.ServeHTTP(w, r)
		if w.Code != code || calls != count || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Location") != "" || code != 200 && w.Body.Len() != 0 {
			t.Fatal(w.Code, calls)
		}
		return w.Body.String()
	}
	old := check(200, 1)
	now = now.Add(49 * time.Second)
	status = 503
	if old == "" || check(200, 1) != old {
		t.Fatal("cache")
	}
	now = now.Add(time.Second)
	check(503, 2)
	status = 302
	check(503, 3)
	status = 200
	body = fixture(t)
	if check(200, 4) == old {
		t.Fatal("rotation")
	}
	now = now.Add(time.Minute)
	for i, raw := range []string{"{", "{}", "{\"keys\":[]} ", strings.Repeat(" ", MaxBytes) + body, strings.Replace(body, "RS256", "none", 1), strings.Replace(body, "AQAB", "AA", 1), strings.Replace(body, "demo", "", 1)} {
		body = raw
		check(503, 5+i)
	}
}

func TestFeedParallel(t *testing.T) {
	body := fixture(t)
	var calls atomic.Int32
	gate := make(chan struct{})
	f := newFeed(upstream(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		<-gate
		return reply(body), nil
	}), time.Now)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			w := httptest.NewRecorder()
			f.ServeHTTP(w, request())
			if w.Code != 200 || w.Body.Len() == 0 {
				t.Error("no keys")
			}
		})
	}
	close(gate)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
}

func TestFeedLifetime(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, tc := range []struct {
		directive, age string
		want           time.Duration
	}{
		{"max-age=600", "0", 300 * time.Second}, {"max-age=80", "25", 55 * time.Second}, {"max-age=80", "0", 60 * time.Second},
		{"max-age=60, no-store", "0", 0}, {"max-age=60, no-cache", "0", 0}, {"max-age=60", "invalid", 0}, {"max-age=1,max-age=5", "0", 0}, {"", "0", 0},
	} {
		h := http.Header{"Cache-Control": {tc.directive}, "Age": {tc.age}, "Date": {now.Add(-20 * time.Second).Format(http.TimeFormat)}}
		got := freshUntil(h, now)
		if tc.want == 0 && !got.IsZero() || tc.want > 0 && got.Sub(now) != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestExpiredResponse(t *testing.T) {
	body := fixture(t)
	now := time.Now()
	f := newFeed(upstream(func(*http.Request) (*http.Response, error) {
		res := reply(body)
		res.Header.Set("Age", "60")
		return res, nil
	}), func() time.Time { return now })
	w := httptest.NewRecorder()
	f.ServeHTTP(w, request())
	if w.Code != 503 || w.Body.Len() != 0 {
		t.Fatal("stale response")
	}
}

func TestMicrosoftFeed(t *testing.T) {
	google := fixture(t)
	personal := strings.Replace(fixture(t), `"alg":"RS256"`, `"issuer":"`+MicrosoftIssuer+`","use":"sig","x5c":["extra"]`, 1)
	if len(publicKeys([]byte(personal), false)) != 0 || len(publicKeys([]byte(google), true)) != 0 {
		t.Fatal("issuer boundary")
	}
	for _, bad := range []string{strings.Replace(personal, `"issuer"`, `"alg":null,"issuer"`, 1), strings.Replace(personal, MicrosoftIssuer, "https://example.invalid", 1), strings.Replace(personal, `"sig"`, `"enc"`, 1), strings.Replace(personal, `"issuer"`, `"alg":"other","issuer"`, 1)} {
		if len(publicKeys([]byte(bad), true)) != 0 {
			t.Fatal("wrong issuer, purpose or algorithm")
		}
	}
	if len(publicKeys([]byte(strings.Replace(personal, MicrosoftIssuer, "https://login.microsoftonline.com/{tenantid}/v2.0", 1)), true)) == 0 {
		t.Fatal("tenant template")
	}
	calls := map[string]int{}
	h := providers(upstream(func(r *http.Request) (*http.Response, error) {
		calls[r.URL.String()]++
		if len(r.Header) != 0 || r.Method != "GET" || r.Body != nil {
			t.Fatal("unexpected upstream data")
		}
		switch r.URL.String() {
		case URL:
			return reply(google), nil
		case MicrosoftURL:
			return reply(personal), nil
		default:
			t.Fatal("destination")
			return nil, nil
		}
	}), time.Now)
	for _, path := range []string{"/keys", MicrosoftPath, "/keys", MicrosoftPath, MicrosoftPath + "?x", MicrosoftPath + "/other"} {
		r := request()
		r.RequestURI = path
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		switch path {
		case "/keys":
			if w.Code != 200 || w.Body.String() != string(publicKeys([]byte(google), false)) {
				t.Fatal("google")
			}
		case MicrosoftPath:
			if w.Code != 200 || w.Body.String() != string(publicKeys([]byte(personal), true)) || strings.Contains(w.Body.String(), "extra") {
				t.Fatal("microsoft")
			}
		default:
			if w.Code != 403 {
				t.Fatal("unexpected path")
			}
		}
	}
	if calls[URL] != 1 || calls[MicrosoftURL] != 1 {
		t.Fatal("cache")
	}
}
