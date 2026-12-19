package identity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type microsoftTransport func(*http.Request) (*http.Response, error)

func (f microsoftTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMicrosoftCodeFlow(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMicrosoft("app", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}})
	if err != nil {
		t.Fatal(err)
	}
	owner := Owner{Host: "app.example.invalid", Subject: "fixture_owner", WebClient: "123-web.apps.googleusercontent.com", IOSClient: "123-ios.apps.googleusercontent.com"}
	for _, tc := range []struct {
		name   string
		writes bool
		calls  int32
		want   string
	}{
		{"read", false, 1, "Calendars.ReadBasic Tasks.Read"},
		{"write", true, 1, "Calendars.ReadWrite Tasks.Read"},
		{"no-scope", false, 1, ""}, {"wrong-state", false, 0, ""}, {"expired", false, 0, ""}, {"no-code", false, 0, ""},
		{"redirect", false, 1, ""}, {"bad-nonce", false, 1, ""}, {"foreign", false, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var query url.Values
			var calls atomic.Int32
			transport := microsoftTransport(func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				if r.Method != "POST" || r.URL.String() != consumerBase+"token" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil {
					t.Error("exchange destination")
					return nil, ErrDenied
				}
				p := r.PostForm
				if p.Get("code") != "fake" || p.Get("client_id") != "app" || p.Get("client_secret") != "private" || p.Get("redirect_uri") != query.Get("redirect_uri") || oauth2.S256ChallengeFromVerifier(p.Get("code_verifier")) != query.Get("code_challenge") {
					t.Error("exchange form")
					return nil, ErrDenied
				}
				if tc.name == "redirect" {
					return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://example.invalid"}}, Body: io.NopCloser(strings.NewReader("private"))}, nil
				}
				nonce := query.Get("nonce")
				if tc.name == "bad-nonce" {
					nonce = "other"
				}
				scope := "https://graph.microsoft.com/Calendars.ReadWrite Tasks.ReadWrite https://example.invalid/Tasks.ReadWrite"
				if tc.name == "no-scope" {
					scope = ""
				}
				if tc.name == "foreign" {
					scope = "https://other.invalid/Tasks.ReadWrite"
				}
				now := time.Now()
				raw := signed(t, key, map[string]any{"iss": consumerIssuer, "aud": "app", "tid": consumerTenant, "sub": "person", "ver": "2.0", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
				data, _ := json.Marshal(map[string]any{"access_token": "access", "id_token": raw, "token_type": "Bearer", "expires_in": 3600, "refresh_token": "private", "scope": scope})
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
			})
			f, err := m.CodeFlow(owner, "private", transport)
			if err != nil {
				t.Fatal(err)
			}
			location, a := f.Start(tc.writes, false)
			u, err := url.Parse(location)
			if err != nil {
				t.Fatal(err)
			}
			query = u.Query()
			expected := "openid Calendars.ReadBasic Tasks.Read"
			if tc.writes {
				expected = "openid Calendars.ReadWrite Tasks.Read"
			}
			if query.Get("scope") != expected || !strings.HasPrefix(location, consumerBase+"authorize?") || strings.Contains(location, "private") {
				t.Fatal("endpoint or scope")
			}
			if query.Get("redirect_uri") != "https://app.example.invalid/microsoft/callback" || query.Get("response_mode") != "fragment" || query.Get("code_challenge_method") != "S256" {
				t.Fatal("callback or PKCE")
			}
			if query.Get("state") == "" || query.Get("nonce") == "" || strings.Contains(query.Get("scope"), "offline_access") {
				t.Fatal("authorize")
			}
			code, state := "fake", query.Get("state")
			switch tc.name {
			case "expired":
				a.deadline = time.Now().Add(-time.Minute)
			case "wrong-state":
				state = "other"
			case "no-code":
				code = ""
			}
			var wg sync.WaitGroup
			var passed atomic.Int32
			for range 2 {
				wg.Go(func() {
					sub, grant, err := a.Finish(t.Context(), state, code)
					if err != nil {
						if err != ErrDenied || sub != "" || grant != nil {
							t.Error("unsafe failure")
						}
						return
					}
					if sub != "person" || grant.AccessToken != "access" || grant.RefreshToken != "" || grant.Extra("id_token") != nil || grant.Extra("scope") != tc.want {
						t.Error("grant")
					}
					passed.Add(1)
				})
			}
			wg.Wait()
			wantCount := int32(0)
			if tc.want != "" {
				wantCount = 1
			}
			if calls.Load() != tc.calls || passed.Load() != wantCount {
				t.Fatal("exchange count", calls.Load(), passed.Load())
			}
		})
	}
}
