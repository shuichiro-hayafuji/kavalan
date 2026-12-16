// Package testoidc は架空の鍵でログイン試験を行う。
package testoidc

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
)

type Keys struct{ Key *rsa.PrivateKey }

func (m Keys) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "GET" || r.URL.String() != "https://www.googleapis.com/oauth2/v3/certs" || r.Header.Get("Authorization") != "" || m.Key == nil {
		return nil, fmt.Errorf("unexpected certificate request")
	}
	data := fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"demo","alg":"RS256","e":"AQAB","n":%q}]}`, base64.RawURLEncoding.EncodeToString(m.Key.N.Bytes()))
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func Signed(k *rsa.PrivateKey, claims map[string]any) (string, error) {
	enc := base64.RawURLEncoding.EncodeToString
	b, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	data := enc([]byte(`{"alg":"RS256","kid":"demo"}`)) + "." + enc(b)
	hash := sha256.Sum256([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, hash[:])
	if err != nil {
		return "", err
	}
	return data + "." + enc(sig), nil
}
