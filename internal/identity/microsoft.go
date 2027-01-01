package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity/keyfeed"
)

const consumerTenant = "9188040d-6c67-4c5b-b112-36a304b66dad"
const consumerIssuer = keyfeed.MicrosoftIssuer

// Microsoft は外部連携専用。KAVALANのログインには使わない。
type Microsoft struct {
	app      string
	verifier *oidc.IDTokenVerifier
}

// LocalMicrosoft は本人用APIから専用ソケットを通じて検証鍵だけを取得する。
func LocalMicrosoft(app string) (*Microsoft, error) {
	return localMicrosoft(app, localKeys(keySocket))
}

func localMicrosoft(app string, source *keySource) (*Microsoft, error) {
	ms := *source
	ms.microsoft = true
	client := &http.Client{Transport: &ms, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return NewMicrosoft(app, loginKeys{client, keyfeed.MicrosoftURL})
}

// keys はサーバーが信頼する個人用テナントの検証鍵に限る。
func NewMicrosoft(app string, keys oidc.KeySet) (*Microsoft, error) {
	if app == "" || strings.TrimSpace(app) != app || keys == nil {
		return nil, ErrDenied
	}
	return &Microsoft{app: app, verifier: oidc.NewVerifier(consumerIssuer, keys, &oidc.Config{
		ClientID: app, SupportedSigningAlgs: []string{"RS256"},
	})}, nil
}

// Begin は認可コード交換で同時に受け取ったトークンを一度だけ照合する。
// 戻り値のsubは、呼び出し側で登録済みのMicrosoft本人識別子と照合する。
func (m *Microsoft) Begin() (string, func(context.Context, string, string) (string, error)) {
	return m.beginAt(time.Now())
}

func (m *Microsoft) beginAt(start time.Time) (string, func(context.Context, string, string) (string, error)) {
	var random [32]byte
	rand.Read(random[:])
	nonce := base64.RawURLEncoding.EncodeToString(random[:])
	return nonce, m.verification(start, nonce, "", nil)
}

// BeginRenewal は更新時に署名済みの本人と、同じ応答のアクセストークンで
// 照会した本人の両方を登録済みの識別子と照合する。
func (m *Microsoft) BeginRenewal(subject string, userInfo func(context.Context, string) (string, error)) func(context.Context, string, string) (string, error) {
	return m.verification(time.Now(), "", subject, userInfo)
}

func (m *Microsoft) verification(start time.Time, nonce, subject string, userInfo func(context.Context, string) (string, error)) func(context.Context, string, string) (string, error) {
	deadline := start.Add(attemptLife)
	var once sync.Once
	return func(ctx context.Context, raw, access string) (string, error) {
		var sub string
		once.Do(func() {
			if m == nil || m.verifier == nil || ctx.Err() != nil || !time.Now().Before(deadline) {
				return
			}
			if raw == "" || len(raw) > 16384 || access == "" || raw == access || len(access) > 32768 || strings.ContainsAny(access, " \t\n\r") {
				return
			}
			token, err := m.verifier.Verify(ctx, raw)
			if err != nil || token.Nonce != nonce || len(token.Audience) != 1 || token.Audience[0] != m.app {
				return
			}
			if token.Subject == "" || strings.TrimSpace(token.Subject) != token.Subject {
				return
			}
			if nonce == "" && (token.Subject != subject || userInfo == nil) {
				return
			}
			var claims struct {
				Tenant    string  `json:"tid"`
				Presenter *string `json:"azp"`
				Version   string  `json:"ver"`
			}
			if token.Claims(&claims) != nil || claims.Tenant != consumerTenant || claims.Version != "2.0" || (claims.Presenter != nil && *claims.Presenter != m.app) {
				return
			}
			if token.AccessTokenHash != "" && token.VerifyAccessToken(access) != nil {
				return
			}
			now := time.Now()
			if token.IssuedAt.Before(start.Add(-time.Minute)) || token.IssuedAt.After(now.Add(time.Minute)) || !token.IssuedAt.Before(token.Expiry) {
				return
			}
			if !now.Before(token.Expiry) || !now.Before(deadline) || ctx.Err() != nil {
				return
			}
			if nonce == "" {
				id, err := userInfo(ctx, access)
				if err != nil || id != subject || ctx.Err() != nil || !time.Now().Before(token.Expiry) || !time.Now().Before(deadline) {
					return
				}
			}
			sub = token.Subject
		})
		if sub == "" {
			return "", ErrDenied
		}
		return sub, nil
	}
}
