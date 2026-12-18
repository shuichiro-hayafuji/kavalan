//go:build postgreschecks

package identity

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"time"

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
