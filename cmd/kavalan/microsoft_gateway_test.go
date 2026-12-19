//go:build ownerchecks && postgreschecks

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
)

// 認可画面の代わりに試験ブラウザがnonceを架空のコードに含める。
// 本人用サーバーのコード交換、署名確認、セッション照合はそのまま通す。
type microsoftFixture struct{ sign func(string) (string, error) }

func (m *microsoftFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	switch r.Method + " " + r.URL.String() {
	case "POST https://login.microsoftonline.com/consumers/oauth2/v2.0/token":
		if r.ParseForm() != nil || r.PostForm.Get("client_id") != "app" || r.PostForm.Get("client_secret") != "fake" || r.PostForm.Get("code_verifier") == "" || !strings.HasPrefix(r.PostForm.Get("code"), "mock-") {
			return nil, identity.ErrDenied
		}
		id, err := m.sign(strings.TrimPrefix(r.PostForm.Get("code"), "mock-"))
		if err != nil {
			return nil, err
		}
		data, _ := json.Marshal(map[string]any{"id_token": id, "access_token": "fixture", "expires_in": 3600, "token_type": "Bearer", "scope": "Calendars.ReadWrite Tasks.ReadWrite"})
		body = string(data)
	case "GET https://graph.microsoft.com/v1.0/me/calendar?$select=id,canEdit":
		body = `{"id":"calendar","canEdit":true}`
	case "GET https://graph.microsoft.com/v1.0/me/todo/lists?$select=id,displayName,isOwner,isShared":
		body = `{"value":[{"id":"tasks","isOwner":true,"isShared":false,"displayName":"KAVALAN"}]}`
	default:
		return nil, identity.ErrDenied
	}
	if r.Method == "GET" && r.Header.Get("Authorization") != "Bearer fixture" {
		return nil, identity.ErrDenied
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
}

func TestMicrosoftGateway(t *testing.T) {
	if os.Getenv("OWNER_GRAPH_FIXTURE") != "isolated" {
		t.Skip("isolated owner environment only")
	}
	o, err := config("/run/secrets/owner.json")
	if err != nil || o.Host != "owner.example.invalid" || o.Subject != "only-fixture" {
		t.Fatal("fixture only")
	}
	pool, err := pgxpool.New(t.Context(), "host=/var/run/postgresql user=kavalan dbname=kavalan pool_max_conns=4 sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	transport := &microsoftFixture{}
	flow, sign, err := identity.TestMicrosoft(o, transport)
	if err != nil {
		t.Fatal(err)
	}
	transport.sign = sign
	_, _, targets := msgraph.NewDemo()
	link := &graphLink{binding: graphBinding{flow: flow, transport: transport, targets: targets, subject: "owner", taskOptions: true}}
	app, err := ownerAPI(t.Context(), pool, o, connections{graph: link})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := server(o, app)
	if err != nil {
		t.Fatal(err)
	}
	if err = unixhttp.Serve(t.Context(), "/run/kavalan/api.sock", handler); err != nil {
		t.Fatal(err)
	}
}
