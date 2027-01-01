package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

const consumerBase = "https://login.microsoftonline.com/consumers/oauth2/v2.0/"

// MicrosoftCode は本人用サーバーの設定だけから作る。Googleログインと別の認可を開始する。
type MicrosoftCode struct {
	provider *Microsoft
	config   oauth2.Config
	client   *http.Client
}

func (m *Microsoft) CodeFlow(owner Owner, secret string, transport http.RoundTripper) (*MicrosoftCode, error) {
	if m == nil || m.verifier == nil || !owner.valid() || secret == "" || strings.TrimSpace(secret) != secret || transport == nil {
		return nil, ErrDenied
	}
	return &MicrosoftCode{
		provider: m,
		config: oauth2.Config{ClientID: m.app, ClientSecret: secret, RedirectURL: "https://" + owner.Host + "/microsoft/callback",
			Endpoint: oauth2.Endpoint{AuthURL: consumerBase + "authorize", TokenURL: consumerBase + "token", AuthStyle: oauth2.AuthStyleInParams}},
		client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

// MicrosoftAttempt は連携を開始したセッションに紐づけ、一度だけ使う。
type MicrosoftAttempt struct {
	once                     sync.Once
	state, verifier          string
	calendarWrite, taskWrite bool
	deadline                 time.Time
	config                   oauth2.Config
	client                   *http.Client
	verify                   func(context.Context, string, string) (string, error)
}

// Start は保存先確認が既定。書き込みの要求は対象ごとに明示する。
func (f *MicrosoftCode) Start(calendarWrite, taskWrite bool) (string, *MicrosoftAttempt) {
	cfg := f.config
	calendar, tasks := "Calendars.ReadBasic", "Tasks.Read"
	if calendarWrite {
		calendar = "Calendars.ReadWrite"
	}
	if taskWrite {
		tasks = "Tasks.ReadWrite"
	}
	cfg.Scopes = []string{"openid", calendar, tasks}
	var random [32]byte
	rand.Read(random[:])
	nonce, verify := f.provider.Begin()
	a := &MicrosoftAttempt{
		calendarWrite: calendarWrite, taskWrite: taskWrite,
		state: base64.RawURLEncoding.EncodeToString(random[:]), verifier: oauth2.GenerateVerifier(),
		deadline: time.Now().Add(attemptLife), config: cfg, client: f.client, verify: verify,
	}
	return cfg.AuthCodeURL(a.state, oauth2.S256ChallengeOption(a.verifier), oauth2.SetAuthURLParam("nonce", nonce), oauth2.SetAuthURLParam("response_mode", "fragment")), a
}

// Matches は同じ端末の別タブから戻った古い応答を、進行中の試行を消費せずに退ける。
func (a *MicrosoftAttempt) Matches(state string) bool {
	return a != nil && state != "" && a.state == state && time.Now().Before(a.deadline)
}

// Finish は認可コードを一度だけ交換する。交換先のエラー本文や更新用トークンを返さない。
func (a *MicrosoftAttempt) Finish(ctx context.Context, state, code string) (string, *oauth2.Token, error) {
	var subject string
	var grant *oauth2.Token
	if a == nil {
		return "", nil, ErrDenied
	}
	a.once.Do(func() {
		if a.verify == nil || ctx.Err() != nil || !a.Matches(state) {
			return
		}
		if code == "" || len(code) > 16384 || strings.ContainsAny(code, " \r\n\t") {
			return
		}
		ctx, cancel := context.WithDeadline(ctx, a.deadline)
		defer cancel()
		tok, err := a.config.Exchange(context.WithValue(ctx, oauth2.HTTPClient, a.client), code, oauth2.VerifierOption(a.verifier))
		if err != nil || tok == nil || !tok.Valid() || tok.Expiry.IsZero() || !strings.EqualFold(tok.TokenType, "Bearer") {
			return
		}
		raw, _ := tok.Extra("id_token").(string)
		sub, err := a.verify(ctx, raw, tok.AccessToken)
		if err != nil || ctx.Err() != nil || !tok.Valid() {
			return
		}
		scope, _ := tok.Extra("scope").(string)
		limited := LimitMicrosoftScopes(scope, a.calendarWrite, a.taskWrite)
		if limited == "" {
			return
		}
		subject = sub
		grant = (&oauth2.Token{AccessToken: tok.AccessToken, TokenType: "Bearer", Expiry: tok.Expiry}).WithExtra(map[string]any{"scope": limited})
	})
	if grant == nil {
		return "", nil, ErrDenied
	}
	return subject, grant, nil
}

// LimitMicrosoftScopes は初回と更新時にアプリで使う権限を絞る。発行元の権限は変更しない。
func LimitMicrosoftScopes(scope string, calendarWrite, taskWrite bool) string {
	var out []string
	for _, s := range strings.Split(scope, " ") {
		s = strings.TrimPrefix(s, "https://graph.microsoft.com/")
		switch s {
		case "Calendars.ReadWrite", "Calendars.Read", "Calendars.ReadBasic":
			if !calendarWrite {
				s = "Calendars.ReadBasic"
			}
		case "Tasks.ReadWrite", "Tasks.Read":
			if !taskWrite {
				s = "Tasks.Read"
			}
		default:
			continue
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}
