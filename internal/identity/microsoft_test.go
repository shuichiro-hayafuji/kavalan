package identity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

func TestMicrosoftLink(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}
	if _, err := NewMicrosoft("", keys); err != ErrDenied {
		t.Fatal("empty app")
	}
	if _, err := NewMicrosoft("app", nil); err != ErrDenied {
		t.Fatal("no keys")
	}
	m, err := NewMicrosoft("app", keys)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	digest := sha256.Sum256([]byte("fictional"))
	for _, tc := range []struct {
		name, claim string
		value       any
		ok          bool
	}{
		{"personal", "", nil, true}, {"presenter", "azp", "app", true}, {"paired", "at_hash", base64.RawURLEncoding.EncodeToString(digest[:16]), true},
		{"wrong-token", "at_hash", "different", false}, {"tenant", "tid", "wrong", false},
		{"issuer", "iss", "https://accounts.google.com", false}, {"version", "ver", "1.0", false},
		{"audience", "aud", "wrong", false}, {"additional", "aud", []string{"app", "other"}, false},
		{"other-app", "azp", "wrong", false}, {"subject", "sub", " ", false}, {"nonce", "nonce", "wrong", false},
		{"expired", "exp", now.Add(-time.Minute).Unix(), false}, {"old", "iat", now.Add(-time.Hour).Unix(), false},
		{"future", "iat", now.Add(3 * time.Minute).Unix(), false}, {"timeout", "", nil, false},
		{"signature", "", nil, false}, {"missing-access", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nonce, finish := m.Begin()
			if tc.name == "timeout" {
				nonce, finish = m.beginAt(now.Add(-attemptLife))
			}
			claims := map[string]any{"iss": consumerIssuer, "tid": consumerTenant, "aud": "app", "ver": "2.0", "sub": "person", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}
			if tc.claim != "" {
				claims[tc.claim] = tc.value
			}
			raw := signed(t, key, claims)
			if tc.name == "signature" {
				raw = raw[:len(raw)-12] + "invalid"
			}
			access := "fictional"
			if tc.name == "missing-access" {
				access = ""
			}
			sub, err := finish(t.Context(), raw, access)
			if tc.ok && (err != nil || sub != "person") || !tc.ok && (err != ErrDenied || sub != "") {
				t.Fatalf("unexpected result %v", err)
			}
			if sub, err := finish(t.Context(), raw, "fictional"); err != ErrDenied || sub != "" {
				t.Fatal("replay")
			}
		})
	}
}
