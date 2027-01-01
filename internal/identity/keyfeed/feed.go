// Package keyfeed は本人データを扱わず、署名検証用の公開鍵だけを配信する。
package keyfeed

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const URL = "https://www.googleapis.com/oauth2/v3/certs"
const MicrosoftURL = "https://login.microsoftonline.com/consumers/discovery/v2.0/keys"
const MicrosoftIssuer = "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0"
const MicrosoftPath = "/microsoft"
const Socket = "/run/verification/keys.sock"
const MaxBytes = 128 << 10

type feed struct {
	microsoft bool
	client    *http.Client
	now       func() time.Time
	mu        sync.Mutex
	data      []byte
	expires   time.Time
	loading   *fetch
}

type fetch struct {
	done chan struct{}
	data []byte
}

func Handler(googleOnly bool) http.Handler {
	rt := &http.Transport{DisableCompression: true, MaxResponseHeaderBytes: 8192}
	if googleOnly {
		return newFeed(rt, time.Now)
	}
	return providers(rt, time.Now)
}

// 配信経路とキャッシュは発行元ごとに分ける。受信したURLを外部に転送しない。
func providers(rt http.RoundTripper, now func() time.Time) http.Handler {
	google := newFeed(rt, now)
	microsoft := newFeed(rt, now)
	microsoft.microsoft = true
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI == MicrosoftPath {
			microsoft.ServeHTTP(w, r)
			return
		}
		google.ServeHTTP(w, r)
	})
}

func newFeed(rt http.RoundTripper, now func() time.Time) *feed {
	return &feed{now: now, client: &http.Client{Transport: rt, Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (f *feed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	path := "/keys"
	if f.microsoft {
		path = MicrosoftPath
	}
	if r.Method != http.MethodGet || r.Host != "keys.local" || r.RequestURI != path || r.ContentLength != 0 || len(r.TransferEncoding) != 0 || len(r.Header.Values("Authorization")) != 0 || len(r.Header.Values("Cookie")) != 0 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	data := f.keys(r.Context())
	if len(data) == 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// 取得中の要求だけをまとめる。1件の切断で他のログインを中断しない。
func (f *feed) keys(ctx context.Context) []byte {
	f.mu.Lock()
	if f.now().Before(f.expires) {
		data := f.data
		f.mu.Unlock()
		return data
	}
	if current := f.loading; current != nil {
		f.mu.Unlock()
		select {
		case <-current.done:
			return current.data
		case <-ctx.Done():
			return nil
		}
	}
	job := &fetch{done: make(chan struct{})}
	f.loading = job
	f.mu.Unlock()
	data, expires := f.download()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loading = nil
	f.data = nil
	f.expires = expires
	if expires.After(f.now()) {
		f.data = data
	} else if !expires.IsZero() {
		data = nil
	}
	job.data = data
	close(job.done)
	return data
}

func (f *feed) download() ([]byte, time.Time) {
	start := f.now()
	url := URL
	if f.microsoft {
		url = MicrosoftURL
	}
	res, err := f.client.Get(url)
	if err != nil {
		return nil, time.Time{}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, time.Time{}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, MaxBytes+1))
	if err != nil || len(data) > MaxBytes {
		return nil, time.Time{}
	}
	public := publicKeys(data, f.microsoft)
	if len(public) == 0 || len(public) > MaxBytes {
		return nil, time.Time{}
	}
	return public, freshUntil(res.Header, start)
}

// 署名検証に使う公開フィールドだけを返す。鍵の強度と指数は現行のRSAを前提とする。
func publicKeys(raw []byte, microsoft bool) []byte {
	type key struct {
		Issuer    string          `json:"issuer,omitempty"`
		Kind      string          `json:"kty"`
		ID        string          `json:"kid"`
		Algorithm json.RawMessage `json:"alg"`
		Use       string          `json:"use,omitempty"`
		N         string          `json:"n"`
		E         string          `json:"e"`
	}
	var set struct {
		Keys []key `json:"keys"`
	}
	if json.Unmarshal(raw, &set) != nil || len(set.Keys) == 0 {
		return nil
	}
	seen := map[string]bool{}
	for i := range set.Keys {
		k := &set.Keys[i]
		if microsoft {
			if k.Use != "sig" || (k.Issuer != MicrosoftIssuer && k.Issuer != "https://login.microsoftonline.com/{tenantid}/v2.0") {
				return nil
			}
			// 個人用の公開鍵はalgを省く。署名検証側もRS256に固定する。
			if k.Algorithm == nil {
				k.Algorithm = json.RawMessage(`"RS256"`)
			}
		}
		k.Issuer = ""
		n, err := base64.RawURLEncoding.Strict().DecodeString(k.N)
		if k.Kind != "RSA" || string(k.Algorithm) != `"RS256"` || (k.Use != "" && k.Use != "sig") || k.ID == "" || seen[k.ID] || k.E != "AQAB" ||
			err != nil || len(n) < 256 || len(n) > 1024 || n[0] < 128 || n[len(n)-1]&1 == 0 {
			return nil
		}
		seen[k.ID] = true
	}
	clean, _ := json.Marshal(set)
	return clean
}

func freshUntil(h http.Header, start time.Time) time.Time {
	var lifetime time.Duration
	for _, part := range strings.Split(strings.Join(h.Values("Cache-Control"), ","), ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(strings.ToLower(part)), "=")
		switch strings.TrimSpace(name) {
		case "no-store", "no-cache", "private":
			return time.Time{}
		case "max-age":
			seconds, err := strconv.ParseUint(value, 10, 32)
			if err != nil || seconds == 0 || lifetime != 0 {
				return time.Time{}
			}
			lifetime = time.Duration(seconds) * time.Second
		}
	}
	if lifetime == 0 {
		return time.Time{}
	}
	var age time.Duration
	if date := h.Get("Date"); date != "" {
		when, err := http.ParseTime(date)
		if err != nil {
			return time.Time{}
		}
		age = max(0, start.Sub(when))
	}
	if ages := h.Values("Age"); len(ages) > 0 {
		seconds, err := strconv.ParseUint(ages[0], 10, 32)
		if err != nil || len(ages) != 1 {
			return time.Time{}
		}
		age = max(age, time.Duration(seconds)*time.Second)
	}
	lifetime -= age
	if lifetime <= 0 {
		return start
	}
	return start.Add(min(lifetime, 5*time.Minute))
}
