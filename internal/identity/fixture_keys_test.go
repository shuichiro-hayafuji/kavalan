//go:build ownerchecks

package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity/internal/testoidc"
)

// 使い捨ての試験専用コンテナでだけ動かす。署名鍵はコンテナ内の一時領域に置く。
const privateFixture = "/tmp/fixture-key"

func TestFixtureKeyServer(t *testing.T) {
	if os.Getenv("OWNER_FIXTURE") != "isolated" {
		t.Skip("compose fixture")
	}
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(privateFixture, x509.MarshalPKCS1PrivateKey(key), 0600); e != nil {
		t.Fatal(e)
	}
	ln, e := net.Listen("unix", keySocket)
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	if e = os.Chmod(keySocket, 0660); e != nil {
		t.Fatal(e)
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != "keys.local" || r.RequestURI != "/keys" || r.ContentLength != 0 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			w.WriteHeader(403)
			return
		}
		req, _ := http.NewRequestWithContext(context.Background(), "GET", certificates, nil)
		response, e := (testoidc.Keys{Key: key}).RoundTrip(req)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		io.Copy(w, response.Body)
	})
	t.Fatal(http.Serve(ln, h))
}

// 署名操作はコンテナ内の標準入出力だけに限定し、APIからは呼べない。
func TestFixtureToken(t *testing.T) {
	if os.Getenv("OWNER_FIXTURE") != "isolated" {
		t.Skip("compose fixture")
	}
	var req struct{ Nonce, Client, Case string }
	if json.NewDecoder(io.LimitReader(os.Stdin, 1024)).Decode(&req) != nil || len(req.Nonce) != 43 || (req.Client != "web" && req.Client != "ios") {
		t.Fatal("input")
	}
	data, e := os.ReadFile(privateFixture)
	if e != nil {
		t.Fatal(e)
	}
	key, e := x509.ParsePKCS1PrivateKey(data)
	if e != nil {
		t.Fatal(e)
	}
	sub := "only-fixture"
	switch req.Case {
	case "owner":
	case "other":
		sub = "other-fixture"
	case "bad":
		key, e = rsa.GenerateKey(rand.Reader, 2048)
		if e != nil {
			t.Fatal(e)
		}
	default:
		t.Fatal("case")
	}
	now := time.Now()
	raw, e := testoidc.Signed(key, map[string]any{"iss": issuer, "aud": "123-web.apps.googleusercontent.com", "sub": sub, "azp": "123-" + req.Client + ".apps.googleusercontent.com", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": req.Nonce})
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewEncoder(os.Stdout).Encode(raw); e != nil {
		t.Fatal(e)
	}
}
