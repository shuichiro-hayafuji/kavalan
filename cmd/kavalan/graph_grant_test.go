package main

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"golang.org/x/oauth2"
)

type calendarOnly struct {
	calls int
	t     *testing.T
}

func (c *calendarOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls++
	if r.Method != "GET" || r.URL.Host != "graph.microsoft.com" || r.URL.Path != "/v1.0/me/calendar" || r.Header.Get("Authorization") != "Bearer fixture" {
		c.t.Fatal("unexpected graph request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"calendar","canEdit":true}`))}, nil
}

func TestGraphGrant(t *testing.T) {
	_, _, targets := msgraph.NewDemo()
	transport := &calendarOnly{t: t}
	l := &graphLink{binding: graphBinding{subject: "owner", targets: targets, transport: transport}}
	valid := oauth2.Token{TokenType: "Bearer", AccessToken: "fixture", Expiry: time.Now().Add(time.Hour)}
	grant := func(tok oauth2.Token, scope string) *oauth2.Token {
		return tok.WithExtra(map[string]any{"id_token": "signed", "scope": scope})
	}
	verify := func(ctx context.Context, raw, access string) (string, error) {
		if raw != "signed" || access != "fixture" {
			t.Fatal("unpaired tokens")
		}
		return "owner", nil
	}
	token := grant(valid, "openid https://graph.microsoft.com/Calendars.Read Calendars.Read https://example.invalid/Tasks.ReadWrite")
	if !l.acceptGrant(t.Context(), l.beginReconnect(), token, verify) || !slices.Equal(l.initial.scopes, []string{"Calendars.Read"}) || transport.calls != 1 {
		t.Fatal("read only")
	}
	old := l.beginReconnect()
	l.disconnect()
	if l.acceptGrant(t.Context(), old, token, verify) {
		t.Fatal("reconnected after disconnect")
	}
	expired, bad, missing := valid, valid, valid
	expired.Expiry = time.Now().Add(-time.Hour)
	bad.TokenType = "other"
	missing.Expiry = time.Time{}
	for _, tok := range []*oauth2.Token{nil, grant(valid, "User.Read"), grant(expired, "Tasks.Read"), grant(bad, "Calendars.Read"), grant(missing, "Calendars.Read")} {
		if l.acceptGrant(t.Context(), l.beginReconnect(), tok, verify) {
			t.Fatal("invalid grant")
		}
	}
	if transport.calls != 1 || l.initial.graph != nil {
		t.Fatal("stale grant")
	}
}
