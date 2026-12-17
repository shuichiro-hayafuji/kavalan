// Package plan はMacで動かす本人用デモのChatGPT契約枠を扱う。
package plan

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	issuer   = "https://auth.openai.com"
	auth     = issuer + "/api/accounts"
	resource = "https://api.openai.com/v1"
	callback = "http://127.0.0.1:18471/auth/callback"
	agent    = "dynamic_agent_client"
)

var errSession = errors.New("ChatGPTの認可を確認できません")
var errUpstream = errors.New("ChatGPTから結果を取得できません")
var errQuota = errors.New("契約枠またはレート制限を確認してください")

// このアプリが生成したUUIDv4形式だけを次の認可URLへ渡す。
var savedHostID = regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type registration struct {
	Host, Client, SubjectHash string
	Welcomed                  bool
}
type attempt struct {
	verifier, state, nonce, browser string
	expires                         time.Time
}
type session struct {
	retryAt                              time.Time
	sim                                  simulator
	token, refresh, browser, model, name string
	expires                              time.Time
}
type Connection struct {
	simulated bool
	mu        sync.Mutex
	http      *http.Client
	keys      oidc.KeySet
	path      string
	registration
	active  *session
	pending *attempt
}

func random() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func digest(s string) string {
	hash := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}
func Open(dir string) (*Connection, error) {
	if !filepath.IsAbs(dir) {
		return nil, errSession
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, errSession
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errSession
	}
	client := &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	c := &Connection{http: client, path: filepath.Join(dir, "registration.json")}
	c.keys = oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client), issuer+"/.well-known/jwks.json")
	if stat, e := os.Lstat(c.path); errors.Is(e, os.ErrNotExist) {
		var b [16]byte
		rand.Read(b[:])
		b[6] = b[6]&15 | 64
		b[8] = b[8]&63 | 128
		c.Host = fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
		if e := c.save(c.registration, true); e != nil {
			return nil, e
		}
	} else {
		if e != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 || stat.Size() > 8192 {
			return nil, errSession
		}
		buf, e := os.ReadFile(c.path)
		if e != nil || json.Unmarshal(buf, &c.registration) != nil || !savedHostID.MatchString(c.Host) || c.Client == agent || (c.Client == "") != (c.SubjectHash == "") {
			return nil, errSession
		}
	}
	return c, nil
}

// ホストと登録情報のみ保存する。トークンはプロセス終了で破棄する。
func (c *Connection) save(r registration, initial bool) error {
	f, e := os.CreateTemp(filepath.Dir(c.path), ".new-*")
	if e != nil {
		return errSession
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(r)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() != nil || e != nil {
		return errSession
	}
	if initial {
		e = os.Link(f.Name(), c.path)
	} else {
		e = os.Rename(f.Name(), c.path)
	}
	if e != nil {
		return errSession
	}
	c.registration = r
	return nil
}

func (c *Connection) begin() (string, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active != nil {
		return "", "", errSession
	}
	a := &attempt{random(), random(), random(), random(), time.Now().Add(10 * time.Minute)}
	c.pending = a
	v := url.Values{
		"response_type": {"code"}, "redirect_uri": {callback}, "resource": {resource}, "client_id": {c.Client},
		"scope":             {"openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"},
		"ext_agent_host_id": {c.Host}, "state": {a.state}, "nonce": {a.nonce}, "code_challenge": {digest(a.verifier)}, "code_challenge_method": {"S256"},
	}
	if c.Client == "" {
		v.Set("client_id", agent)
		v.Set("agent_name_hint", "KAVALAN")
	}
	return auth + "/authorize?" + v.Encode(), a.browser, nil
}

type grant struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	ID      string `json:"id_token"`
	Type    string `json:"token_type"`
	Life    int64  `json:"expires_in"`
	Scope   string `json:"scope"`
}

func (c *Connection) exchange(ctx context.Context, v url.Values) (grant, error) {
	v.Set("resource", resource)
	req, e := http.NewRequestWithContext(ctx, "POST", auth+"/oauth/token", strings.NewReader(v.Encode()))
	if e != nil {
		return grant{}, errSession
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, e := c.http.Do(req)
	if e != nil {
		return grant{}, errUpstream
	}
	defer res.Body.Close()
	var g grant
	if res.StatusCode == http.StatusTooManyRequests {
		// exchange は連携と更新のいずれでもロック中に呼ぶ。
		if v.Get("grant_type") == "refresh_token" && c.active != nil {
			c.active.pause(res.Header.Get("Retry-After"), time.Now())
		}
		return g, errQuota
	}
	if res.StatusCode >= 500 {
		return g, errUpstream
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&g) != nil || g.Access == "" || g.Refresh == "" || !strings.EqualFold(g.Type, "bearer") || g.Life < 1 || g.Life > 86400 {
		return grant{}, errSession
	}
	if g.Scope != "" || v.Get("grant_type") != "refresh_token" {
		for _, scope := range []string{"chatgpt.tokens.use.direct", "resource.invoke"} {
			if !slices.Contains(strings.Fields(g.Scope), scope) {
				return grant{}, errSession
			}
		}
	}
	return g, nil
}
func (c *Connection) finish(ctx context.Context, q url.Values, browser string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.pending
	if a == nil || browser != a.browser || len(q["state"]) != 1 || q.Get("state") != a.state {
		return "", errSession
	}
	c.pending = nil
	if time.Now().After(a.expires) || q.Has("error") || len(q["code"]) != 1 || q.Get("code") == "" || len(q["client_id"]) > 1 {
		return "", errSession
	}
	client := q.Get("client_id")
	if c.Client != "" {
		if q.Has("client_id") && client != c.Client {
			return "", errSession
		}
		client = c.Client
	}
	if client == "" || client == agent || len(client) > 512 {
		return "", errSession
	}
	g, e := c.exchange(ctx, url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "redirect_uri": {callback}, "code": {q.Get("code")}, "code_verifier": {a.verifier}})
	if e != nil {
		return "", e
	}
	verifier := oidc.NewVerifier(issuer, c.keys, &oidc.Config{ClientID: client, SupportedSigningAlgs: []string{"RS256"}})
	token, e := verifier.Verify(ctx, g.ID)
	if e != nil || token.Nonce != a.nonce || token.Subject == "" {
		return "", errSession
	}
	r := c.registration
	subject := digest(token.Subject)
	if r.SubjectHash != "" && r.SubjectHash != subject {
		return "", errSession
	}
	r.Client, r.SubjectHash = client, subject
	if e = c.save(r, false); e != nil {
		return "", e
	}
	s := &session{token: g.Access, refresh: g.Refresh, browser: random(), expires: time.Now().Add(time.Duration(g.Life) * time.Second)}
	c.active = s
	return s.browser, nil
}
func (c *Connection) authorize(ctx context.Context, browser string) (session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.active
	key, delegated := ctx.Value(simulatorKey{}).(string)
	if s == nil || s.browser != browser || (delegated && !s.sim.valid(key)) {
		return session{}, errSession
	}
	if time.Now().Before(s.retryAt) {
		return session{}, errQuota
	}
	if time.Until(s.expires) < time.Minute {
		g, e := c.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {c.Client}, "refresh_token": {s.refresh}})
		if e != nil {
			if e == errSession {
				c.active = nil
			}
			return session{}, e
		}
		s.token, s.refresh, s.expires = g.Access, g.Refresh, time.Now().Add(time.Duration(g.Life)*time.Second)
	}
	return *s, nil
}
func (c *Connection) signout(ctx context.Context, browser string) error {
	c.mu.Lock()
	if c.active == nil || c.active.browser != browser {
		c.mu.Unlock()
		return errSession
	}
	v := url.Values{"token": {c.active.refresh}, "token_type_hint": {"refresh_token"}, "client_id": {c.Client}}
	c.active = nil
	c.pending = nil
	c.mu.Unlock()
	req, e := http.NewRequestWithContext(ctx, "POST", auth+"/oauth/revoke", strings.NewReader(v.Encode()))
	if e != nil {
		return errUpstream
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, e := c.http.Do(req)
	if e != nil {
		return errUpstream
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errUpstream
	}
	return nil
}
