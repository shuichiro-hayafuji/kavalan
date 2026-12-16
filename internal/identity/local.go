//go:build localstack

package identity

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity/internal/testoidc"
)

// LocalAccounts はローカル試験専用。署名鍵と検証鍵は起動ごとに作り直す。
func LocalAccounts(host string, next http.Handler, short bool) (http.Handler, error) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	keys := testoidc.Keys{Key: k}
	web, err := newGoogle("owner", "web", "web", keys)
	if err != nil {
		return nil, err
	}
	ios, err := newGoogle("owner", "web", "ios", keys)
	if err != nil {
		return nil, err
	}
	s, err := NewSessions(host, web, ios, next)
	if err != nil {
		return nil, err
	}
	if short {
		s.lifetime = 4 * time.Second
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/mock-account", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Nonce, Account string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&in) != nil || (in.Account != "owner" && in.Account != "other") {
			w.WriteHeader(400)
			return
		}
		now := time.Now()
		token, err := testoidc.Signed(k, map[string]any{"iss": issuer, "sub": in.Account, "aud": "web", "azp": r.Header.Get("X-Kavalan-Client"), "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": in.Nonce})
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(token))
	})
	mux.HandleFunc("/", s.BehindProxy)
	return mux, nil
}
