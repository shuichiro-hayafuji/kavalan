package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const cookieName = "__Host-kavalan"
const sessionLife = 12 * time.Hour

// PlanSession はログインごとの接続を識別する。Cookieや本人の識別子は含めない。
// ポインタを比較するため、サイズがゼロの構造体にはしない。
type PlanSession struct{ _ byte }
type planSessionKey struct{}

func CurrentPlanSession(ctx context.Context) *PlanSession {
	if ctx.Err() != nil {
		return nil
	}
	session, _ := ctx.Value(planSessionKey{}).(*PlanSession)
	return session
}

type entry struct {
	plan   *PlanSession
	work   map[context.Context]context.CancelFunc
	client string
	until  time.Time
	finish func(context.Context, string) error
	active bool
}

// Sessions は本人専用APIの手前で端末ごとにログイン状態を確認する。
// 試作ではプロセスを終了すると全端末がログアウトする。
type Sessions struct {
	host     string
	web, ios *Google
	next     http.Handler
	mu       sync.Mutex
	entries  map[[32]byte]*entry
	now      func() time.Time
	lifetime time.Duration
}

func NewSessions(host string, web, ios *Google, next http.Handler) (*Sessions, error) {
	if host == "" || strings.ContainsAny(host, "/ @?#\\\r\n\t") || next == nil || web == nil || ios == nil || web.verifier == nil || ios.verifier == nil || web.subject != ios.subject || web.presenter == ios.presenter {
		return nil, ErrDenied
	}
	return &Sessions{host: host, web: web, ios: ios, next: next, entries: make(map[[32]byte]*entry), now: time.Now, lifetime: sessionLife}, nil
}

func setCookie(w http.ResponseWriter, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: seconds, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *Sessions) issue(w http.ResponseWriter, e *entry, life time.Duration) {
	var key [32]byte
	rand.Read(key[:])
	value := base64.RawURLEncoding.EncodeToString(key[:])
	e.until = s.now().Add(life)
	s.entries[sha256.Sum256([]byte(value))] = e
	setCookie(w, value, int(life/time.Second))
}

func (s *Sessions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, r.TLS != nil)
}

// BehindProxy は信頼するCaddyからしか接続できない専用ネットワークで使う。
// 通常のServeHTTPは転送ヘッダーを信用しない。
func (s *Sessions) BehindProxy(w http.ResponseWriter, r *http.Request) {
	proto := r.Header.Values("X-Forwarded-Proto")
	s.serve(w, r, len(proto) == 1 && proto[0] == "https")
}
func (s *Sessions) serve(w http.ResponseWriter, r *http.Request, secure bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	clients := r.Header.Values("X-Kavalan-Client")
	if !secure || r.Host != s.host || len(clients) != 1 || (clients[0] != "web" && clients[0] != "ios") {
		w.WriteHeader(403)
		return
	}
	client := clients[0]
	origins := r.Header.Values("Origin")
	if len(origins) > 1 || len(origins) == 1 && origins[0] != "https://"+s.host || client == "web" && r.Method != "GET" && len(origins) == 0 {
		w.WriteHeader(403)
		return
	}
	cookies := r.CookiesNamed(cookieName)
	if len(cookies) > 1 {
		w.WriteHeader(401)
		return
	}
	var value string
	if len(cookies) == 1 {
		value = cookies[0].Value
	}
	key := sha256.Sum256([]byte(value))
	path := r.URL.Path
	login := path == "/v1/login/start" || path == "/v1/login/finish" || path == "/v1/logout"
	if login && (r.Method != "POST" || r.URL.RawQuery != "") {
		w.WriteHeader(400)
		return
	}

	s.mu.Lock()
	now := s.now()
	for id, e := range s.entries {
		if !now.Before(e.until) {
			e.stopWork()
			delete(s.entries, id)
		}
	}
	current := s.entries[key]
	if current != nil && current.client != client {
		s.mu.Unlock()
		w.WriteHeader(401)
		return
	}
	switch path {
	case "/v1/login/start":
		if current != nil && current.active {
			s.mu.Unlock()
			w.WriteHeader(409)
			return
		}
		delete(s.entries, key)
		if len(s.entries) >= 128 {
			s.mu.Unlock()
			w.WriteHeader(429)
			return
		}
		provider := s.web
		if client == "ios" {
			provider = s.ios
		}
		nonce, finish := provider.beginAt(now)
		s.issue(w, &entry{client: client, finish: finish}, attemptLife)
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		challenge := struct {
			Nonce     string
			WebClient string `json:",omitempty"`
		}{Nonce: nonce}
		if client == "web" {
			challenge.WebClient = provider.audience
		}
		_ = json.NewEncoder(w).Encode(challenge)
	case "/v1/login/finish":
		if current == nil || current.finish == nil {
			s.mu.Unlock()
			w.WriteHeader(401)
			return
		}
		finish := current.finish
		current.finish = nil
		s.mu.Unlock()
		// 取得中にも別の要求でログアウトできる。失効した試行からセッションを発行しない。
		var token string
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 18<<10))
		valid := r.Header.Get("Content-Type") == "application/json" && dec.Decode(&token) == nil && dec.Decode(new(any)) == io.EOF && finish(r.Context(), token) == nil
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.entries[key] != current {
			w.WriteHeader(401)
			return
		}
		delete(s.entries, key)
		if !valid || !s.now().Before(current.until) || r.Context().Err() != nil {
			setCookie(w, "", -1)
			w.WriteHeader(401)
			return
		}
		s.issue(w, &entry{client: client, active: true, plan: new(PlanSession)}, s.lifetime)
		w.WriteHeader(204)
	case "/v1/logout":
		if current != nil {
			current.stopWork()
		}
		delete(s.entries, key)
		s.mu.Unlock()
		setCookie(w, "", -1)
		w.WriteHeader(204)
	case "/v1/session":
		s.mu.Unlock()
		if r.Method != "GET" || r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		if current == nil || !current.active {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct{ RemainingMS int64 }{current.until.Sub(now).Milliseconds()})
	default:
		if current == nil || !current.active {
			s.mu.Unlock()
			w.Header().Set("X-Kavalan-Session", "required")
			w.WriteHeader(401)
			return
		}
		ctx, finish := s.beginWork(r.Context(), current, current.until.Sub(now))
		s.mu.Unlock()
		defer finish()
		if strings.HasPrefix(path, "/v1/day/microsoft/") {
			ctx = context.WithValue(ctx, microsoftSessionKey{}, key)
		}
		switch path {
		case "/v1/plan", "/v1/plan/turn", "/v1/plan/reply", "/v1/consult/sessions", "/v1/consult/chat", "/v1/day/extract", "/v1/day/task-extract":
			ctx = context.WithValue(ctx, planSessionKey{}, current.plan)
		}
		s.serveProtected(w, r.WithContext(ctx))
	}
}

type microsoftSessionKey struct{}

// MicrosoftSession は本人ログイン中の同じ端末かを確認する。Cookieやリクエストは保持しない。
func MicrosoftSession(ctx context.Context) func(context.Context) bool {
	key, ok := ctx.Value(microsoftSessionKey{}).([32]byte)
	if !ok || ctx.Err() != nil {
		return nil
	}
	return func(next context.Context) bool {
		other, ok := next.Value(microsoftSessionKey{}).([32]byte)
		return ok && other == key && next.Err() == nil
	}
}
