//go:build postgreschecks

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

type codeReply struct {
	raw   string
	calls int
}

func (c *codeReply) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls++
	if r.Method != "POST" || r.URL.Host != "login.microsoftonline.com" || r.FormValue("code") != "fictional" {
		return nil, identity.ErrDenied
	}
	data, _ := json.Marshal(map[string]any{"access_token": "fixture", "id_token": c.raw, "token_type": "Bearer", "expires_in": 3600, "scope": "Calendars.ReadWrite"})
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
}

func checkMicrosoftSession(t *testing.T, send func(string, string, int) string, restart func(string, connections), client, route *string, login func(string, string, int)) {
	t.Helper()
	reply := &codeReply{}
	flow, sign, err := identity.TestMicrosoft(fixture, reply)
	if err != nil {
		t.Fatal(err)
	}
	_, _, targets := msgraph.NewDemo()
	transport := &calendarOnly{t: t}
	link := &graphLink{binding: graphBinding{subject: "owner", targets: targets, transport: transport, flow: flow}}
	restart("web", connections{graph: link})
	const start = "day/microsoft/start"
	const finish = "day/microsoft/finish"
	begin := func() string {
		var result struct{ URL string }
		if json.Unmarshal([]byte(send(start, "{}", 200)), &result) != nil {
			t.Fatal("authorization url")
		}
		u, err := url.Parse(result.URL)
		if err != nil || u.Query().Get("scope") != "openid Calendars.ReadBasic Tasks.Read" {
			t.Fatal("permissions")
		}
		reply.raw, err = sign(u.Query().Get("nonce"))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]string{"State": u.Query().Get("state"), "Code": "fictional"})
		return string(body)
	}
	send(start, `{"Scopes":["Calendars.ReadWrite"]}`, 400)
	old := begin()
	body := begin()
	send(finish, old, 403)
	*route = "chatgpt"
	send(start, "{}", 403)
	send(finish, body, 403)
	send("day/microsoft/disconnect", "{}", 403)
	*route = ""
	*client = "ios"
	login(fixture.Subject, fixture.IOSClient, 204)
	send(finish, body, 403)
	*client = "web"
	send(finish, body, 204)
	send(finish, body, 403)
	send("day/calendar-access", "{}", 403)
	body = begin()
	send("logout", "{}", 204)
	send(finish, body, 401)
	login(fixture.Subject, fixture.WebClient, 204)
	send(finish, body, 403)
	body = begin()
	send("day/microsoft/disconnect", "{}", 204)
	send(finish, body, 403)
	if reply.calls != 1 || transport.calls != 1 {
		t.Fatal("unexpected calls", reply.calls, transport.calls)
	}
}
