// Package identity は KAVALAN 本人のログインを外部サービスの利用許可と分けて扱う。
package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity/keyfeed"
)

const attemptLife = 5 * time.Minute
const issuer = "https://accounts.google.com"
const certificates = keyfeed.URL

var ErrDenied = errors.New("本人のログインを確認できませんでした")

// Google はサーバー側で端末種別ごとに構成する。リクエストから設定を受け取らない。
type Google struct {
	subject, audience, presenter string
	verifier                     *oidc.IDTokenVerifier
}

// NewGoogle は登録済みの本人の sub、IDトークンの宛先、ログイン元のクライアントを固定する。
func NewGoogle(subject, audience, presenter string) (*Google, error) {
	return newGoogle(subject, audience, presenter, localKeys(keySocket))
}

// 鍵のキャッシュ期限は配信側で管理する。ログインごとに配信中の鍵を
// 照会し、以前の検証で使った鍵をAPI側で無期限に保持しない。
type loginKeys struct{ client *http.Client }

func (k loginKeys) VerifySignature(ctx context.Context, raw string) ([]byte, error) {
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), k.client), certificates)
	return keys.VerifySignature(ctx, raw)
}

func newGoogle(subject, audience, presenter string, transport http.RoundTripper) (*Google, error) {
	if transport == nil {
		return nil, ErrDenied
	}
	for _, v := range []string{subject, audience, presenter} {
		if v == "" || strings.TrimSpace(v) != v {
			return nil, ErrDenied
		}
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	keys := loginKeys{client}
	verifier := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{"RS256"}})
	return &Google{subject, audience, presenter, verifier}, nil
}

// Begin は送信用の nonce とサーバーで保持する一度限りの検証処理を返す。
// 呼び出し元は開始した端末と照合してから検証し、失敗時はログインをやり直す。
func (g *Google) Begin() (string, func(context.Context, string) error) {
	return g.beginAt(time.Now())
}

func (g *Google) beginAt(start time.Time) (string, func(context.Context, string) error) {
	var random [32]byte
	rand.Read(random[:])
	nonce := base64.RawURLEncoding.EncodeToString(random[:])
	deadline := start.Add(attemptLife)
	var once sync.Once
	return nonce, func(ctx context.Context, raw string) error {
		result := ErrDenied
		once.Do(func() {
			if g == nil || g.verifier == nil || len(raw) == 0 || len(raw) > 16384 || ctx.Err() != nil || !time.Now().Before(deadline) {
				return
			}
			token, err := g.verifier.Verify(ctx, raw)
			if err != nil || token.Subject != g.subject || token.Nonce != nonce || len(token.Audience) != 1 || token.Audience[0] != g.audience {
				return
			}
			var claims struct {
				Presenter *string `json:"azp"`
			}
			if token.Claims(&claims) != nil {
				return
			}
			presenter := g.audience
			if claims.Presenter != nil {
				presenter = *claims.Presenter
			}
			if presenter != g.presenter {
				return
			}
			now := time.Now()
			if token.IssuedAt.IsZero() || token.IssuedAt.After(now.Add(time.Minute)) || !token.IssuedAt.Before(token.Expiry) {
				return
			}
			if !now.Before(token.Expiry) || !now.Before(deadline) || ctx.Err() != nil {
				return
			}
			result = nil
		})
		return result
	}
}
