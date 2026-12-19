//go:build postgreschecks

package identity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity/internal/testoidc"
)

// TestSessions は隔離したDB試験でのみ、署名と公開鍵の取得を架空の鍵に置き換える。
func TestSessions(o Owner, next http.Handler) (http.Handler, func(string, string, string) (string, error), error) {
	h, sign, err := TestClientSessions(o, next)
	if err != nil {
		return nil, nil, err
	}
	return h, func(nonce, subject, presenter string) (string, error) {
		return sign(nonce, subject, o.WebClient, presenter)
	}, nil
}

// TestClientSessions は同じ架空の署名鍵で更新前後の宛先を比較する。
func TestClientSessions(o Owner, next http.Handler) (http.Handler, func(string, string, string, string) (string, error), error) {
	if !o.valid() {
		return nil, nil, ErrDenied
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	s, err := o.sessions(next, testoidc.Keys{Key: key})
	if err != nil {
		return nil, nil, err
	}
	sign := func(nonce, subject, audience, presenter string) (string, error) {
		now := time.Now()
		return testoidc.Signed(key, map[string]any{"iss": issuer, "aud": audience, "sub": subject, "azp": presenter, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": nonce})
	}
	return http.HandlerFunc(s.BehindProxy), sign, nil
}

// TestMicrosoft は隔離試験用の個人アカウントにだけ使う。
func TestMicrosoft(o Owner, transport http.RoundTripper) (*MicrosoftCode, func(string) (string, error), error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	m, err := NewMicrosoft("app", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}})
	if err != nil {
		return nil, nil, err
	}
	f, err := m.CodeFlow(o, "fake", transport)
	return f, func(nonce string) (string, error) {
		now := time.Now()
		return testoidc.Signed(key, map[string]any{"iss": consumerIssuer, "tid": consumerTenant, "ver": "2.0", "aud": "app", "sub": "owner", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce": nonce})
	}, err
}
