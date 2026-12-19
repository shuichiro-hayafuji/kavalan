//go:build keychecks

package identity

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity/keyfeed"
	"testing"
)

// scripts/owner/key-check.sh の隔離した読み取り側でだけ実行する。
func TestPublicKeyDelivery(t *testing.T) {
	src := localKeys(keySocket)
	target := certificates
	switch os.Getenv("OWNER_KEY_SOURCE") {
	case "google":
	case "microsoft":
		src.microsoft = true
		target = keyfeed.MicrosoftURL
	default:
		t.Fatal("公開鍵の取得先が未設定です")
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := src.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var set struct {
		Keys []struct{ Kty, Alg, Use, Kid, N, E string }
	}
	if json.NewDecoder(res.Body).Decode(&set) != nil || len(set.Keys) == 0 {
		t.Fatal("公開鍵を取得できません")
	}
	for _, k := range set.Keys {
		if k.Kty != "RSA" || k.Alg != "RS256" || (k.Use != "" && k.Use != "sig") || k.Kid == "" || k.N == "" || k.E == "" {
			t.Fatal("署名検証用の形式と一致しません")
		}
	}
	t.Log("署名検証用の公開鍵の件数", len(set.Keys))
}
