//go:build ownerchecks

package keyfeed

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity/internal/testoidc"
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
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
	// 上流の通信だけを差し替え、公開鍵の検査と配信には運用候補と同じ処理を使う。
	h := newFeed(testoidc.Keys{Key: key}, time.Now)
	t.Fatal(unixhttp.Serve(context.Background(), Socket, h))
}

func TestFixtureReady(t *testing.T) {
	if os.Getenv("OWNER_FIXTURE") != "isolated" {
		t.Skip("compose fixture")
	}
	c, err := net.DialTimeout("unix", Socket, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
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
	raw, e := testoidc.Signed(key, map[string]any{"iss": "https://accounts.google.com", "aud": "123-web.apps.googleusercontent.com", "sub": sub, "azp": "123-" + req.Client + ".apps.googleusercontent.com", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": req.Nonce})
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewEncoder(os.Stdout).Encode(raw); e != nil {
		t.Fatal(e)
	}
}
