package identity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type mockKeys struct{ key *rsa.PrivateKey }

func (m mockKeys) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "GET" || r.URL.String() != certificates || r.Header.Get("Authorization") != "" || m.key == nil {
		return nil, ErrDenied
	}
	data := fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"demo","alg":"RS256","e":"AQAB","n":%q}]}`, base64.RawURLEncoding.EncodeToString(m.key.N.Bytes()))
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func signed(t *testing.T, k *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	b, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	data := enc([]byte(`{"alg":"RS256","kid":"demo"}`)) + "." + enc(b)
	hash := sha256.Sum256([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatal(err)
	}
	return data + "." + enc(sig)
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
			g, err := newGoogle("owner", "web", client, mockKeys{k})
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
	g, err := newGoogle("owner", "web", "web", mockKeys{k})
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
