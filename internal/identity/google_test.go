package identity

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity/internal/testoidc"
	"strings"
	"testing"
	"time"
)

type mockKeys = testoidc.Keys

func signed(t *testing.T, k *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	raw, err := testoidc.Signed(k, claims)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGoogleOwner(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range [][3]string{{"", "web", "web"}, {" owner", "web", "web"}, {"owner", "", "web"}, {"owner", "web", " "}} {
		if _, err := NewGoogle(cfg[0], cfg[1], cfg[2]); err != ErrDenied {
			t.Fatal("設定不足")
		}
	}
	for _, client := range []string{"web", "ios"} {
		t.Run(client, func(t *testing.T) {
			g, err := newGoogle("owner", "web", client, mockKeys{Key: k})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			for _, tc := range []struct {
				name, field string
				value       any
				allow       bool
			}{
				{"other-first", "sub", "other", false},
				{"owner", "", "", true},
				{"other-again", "sub", "other", false},
				{"legacy-issuer", "iss", "accounts.google.com", true},
				{"no-presenter", "azp", nil, client == "web"},
				{"empty-presenter", "azp", "", false},
				{"other-presenter", "azp", "other", false},
				{"other-audience", "aud", "other", false},
				{"extra-audience", "aud", []string{"web", "other"}, false},
				{"other-issuer", "iss", "https://example.invalid", false},
				{"expired", "exp", now.Add(-time.Minute).Unix(), false},
				{"future", "iat", now.Add(time.Minute * 5).Unix(), false},
				{"missing-sub", "sub", nil, false},
				{"other-nonce", "nonce", "other", false},
				{"bad-signature", "", "", false},
				{"keys-unavailable", "", "", false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					verifier := g
					if tc.name == "keys-unavailable" {
						verifier, err = newGoogle("owner", "web", client, mockKeys{})
						if err != nil {
							t.Fatal(err)
						}
					}
					nonce, finish := verifier.Begin()
					claims := map[string]any{"iss": issuer, "sub": "owner", "aud": "web", "azp": client, "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "email": "same@example.invalid", "email_verified": true}
					if tc.field != "" {
						if tc.value == nil {
							delete(claims, tc.field)
						} else {
							claims[tc.field] = tc.value
						}
					}
					raw := signed(t, k, claims)
					if tc.name == "bad-signature" {
						i := strings.LastIndexByte(raw, '.') + 1
						sig, err := base64.RawURLEncoding.DecodeString(raw[i:])
						if err != nil {
							t.Fatal(err)
						}
						sig[0] ^= 1
						raw = raw[:i] + base64.RawURLEncoding.EncodeToString(sig)
					}
					got := finish(t.Context(), raw)
					if (got == nil) != tc.allow || got != nil && got != ErrDenied {
						t.Fatal("本人判定")
					}
					if finish(t.Context(), raw) != ErrDenied {
						t.Fatal("二重使用")
					}
					other, again := verifier.Begin()
					if other == nonce || again(t.Context(), raw) != ErrDenied {
						t.Fatal("別の試行で再利用")
					}
				})
			}
		})
	}
}

func TestLoginConsumedOnce(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	g, err := newGoogle("owner", "web", "web", mockKeys{Key: k})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token := func(nonce string) string {
		return signed(t, k, map[string]any{"iss": issuer, "sub": "owner", "aud": "web", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	}
	nonce, expired := g.beginAt(now.Add(-5 * time.Minute))
	if expired(t.Context(), token(nonce)) != ErrDenied {
		t.Fatal("試行期限")
	}
	nonce, failed := g.Begin()
	if failed(t.Context(), "") != ErrDenied || failed(t.Context(), token(nonce)) != ErrDenied {
		t.Fatal("失敗後の再利用")
	}
	nonce, finish := g.Begin()
	raw := token(nonce)
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- finish(t.Context(), raw) }()
	}
	accepted := 0
	for range cap(results) {
		if <-results == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatal(accepted)
	}
}

func TestGoogleCandidate(t *testing.T) {
	const client = "123-web.apps.googleusercontent.com"
	if _, _, err := BeginGoogleCandidate("not-a-client"); err != ErrDenied {
		t.Fatal("client")
	}
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v, err := newGoogleVerifier(client, client, mockKeys{Key: k})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"ok", "iss", "aud", "azp", "nonce", "iat", "exp", "invalid subject", "empty subject", "no subject", "signature", "expired attempt"} {
		t.Run(field, func(t *testing.T) {
			now := time.Now()
			start := now
			if field == "expired attempt" {
				start = start.Add(-attemptLife)
			}
			nonce, finish := v.begin(start)
			claims := map[string]any{"iss": issuer, "aud": client, "azp": client, "nonce": nonce, "sub": "candidate", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "email": "ignored@example.invalid"}
			switch field {
			case "ok", "signature", "expired attempt":
			case "no subject":
				delete(claims, "sub")
			case "empty subject":
				claims["sub"] = ""
			case "invalid subject":
				claims["sub"] = "a/b"
			case "iat":
				claims["iat"] = now.Add(3 * time.Minute).Unix()
			case "exp":
				claims["exp"] = now.Add(-time.Minute).Unix()
			default:
				claims[field] = "other"
			}
			raw := signed(t, k, claims)
			if field == "signature" {
				raw += "bad"
			}
			sub, err := finish(t.Context(), raw)
			if field == "ok" {
				if sub != "candidate" || err != nil {
					t.Fatal("verified candidate")
				}
			} else if sub != "" || err != ErrDenied {
				t.Fatal("unverified candidate")
			}
			if sub, err = finish(t.Context(), raw); sub != "" || err != ErrDenied {
				t.Fatal("repeated attempt")
			}
		})
	}
}
