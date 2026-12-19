// Package msgraph は本人の既定予定表と専用タスクリストへの通信を扱う。
package msgraph

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

const (
	origin    = "https://graph.microsoft.com/v1.0"
	calendars = "/me/calendar"
	lists     = "/me/todo/lists"
	maxBody   = 2 << 20
	maxPages  = 100
)

type State = dayplan.State

const (
	Unchecked   = dayplan.Unchecked
	Ready       = dayplan.Ready
	Confirmed   = dayplan.Confirmed
	Missing     = dayplan.Missing
	Ambiguous   = dayplan.Ambiguous
	Denied      = dayplan.Denied
	SignIn      = dayplan.SignIn
	Unavailable = dayplan.Unavailable
	Invalid     = dayplan.Invalid
	Mismatch    = dayplan.Mismatch
	Unknown     = dayplan.Unknown
)

type Kind = dayplan.Kind

const (
	Event = dayplan.Event
	Task  = dayplan.Task
)

type Client struct {
	token   string
	expires time.Time
	http    *http.Client
}

func New(token string) *Client {
	return &Client{token: token, http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// NewExpiring は有効期限のない認可応答から接続を作らない。
func NewExpiring(token string, expires time.Time, transport http.RoundTripper) *Client {
	if transport == nil || !time.Now().Before(expires) {
		return nil
	}
	c := New(token)
	c.expires = expires
	c.http.Transport = transport
	return c
}

func (c *Client) Expired() bool {
	return !c.expires.IsZero() && !time.Now().Before(c.expires)
}

func validID(id string) bool {
	return utf8.ValidString(id) && id != "" && id != "." && id != ".." && len(id) <= 2048 && !strings.ContainsAny(id, "/\\?#%\x00\r\n\t ")
}

// 応答の本文やURLに個人情報が含まれるので、呼び出し元には状態だけ返す。
func (c *Client) call(ctx context.Context, method, path string, body, out any) State {
	return c.callWithRevision(ctx, method, path, body, out, "")
}

func validRevision(v string) bool {
	return v != "" && strings.TrimSpace(v) == v && !strings.ContainsAny(v, "*,\r\n\x00") && utf8.ValidString(v)
}

func (c *Client) callWithRevision(ctx context.Context, method, path string, body, out any, revision string) State {
	if method == http.MethodDelete && !validRevision(revision) {
		return Invalid
	}
	if c.Expired() || c.token == "" || strings.ContainsAny(c.token, " \t\r\n") {
		return SignIn
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return Invalid
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, reader)
	if err != nil {
		return Invalid
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if method == http.MethodDelete {
		req.Header.Set("If-Match", revision)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	failure := Unavailable
	if method != http.MethodGet {
		failure = Unknown
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return failure
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusPreconditionFailed:
		if method == http.MethodDelete {
			return Mismatch
		}
		return failure
	case http.StatusUnauthorized:
		return SignIn
	case http.StatusForbidden:
		return Denied
	case http.StatusNotFound:
		return Missing
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return Invalid
	case http.StatusTooManyRequests:
		return Unavailable
	}
	if method == http.MethodDelete && resp.StatusCode == http.StatusNoContent {
		return Ready
	}
	want := http.StatusOK
	if method == http.MethodPost {
		want = http.StatusCreated
	}
	if method == http.MethodDelete || resp.StatusCode != want {
		return failure
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(data) > maxBody || len(bytes.TrimSpace(data)) == 0 || bytes.TrimSpace(data)[0] != '{' || json.Unmarshal(data, out) != nil {
		return failure
	}
	return Ready
}

type page[T any] struct {
	Value []T    `json:"value"`
	Next  string `json:"@odata.nextLink"`
}

// 次ページは同一のGraph API・同一の取得先に限定する。途中で失敗したら部分結果を使わない。
func pages[T any](ctx context.Context, c *Client, path, query string, visit func(T)) State {
	next := path + query
	seen := map[string]bool{}
	for n := 0; n < maxPages; n++ {
		if seen[next] {
			return Unavailable
		}
		seen[next] = true
		var p page[T]
		if state := c.call(ctx, http.MethodGet, next, nil, &p); state != Ready {
			return state
		}
		if p.Value == nil {
			return Unavailable
		}
		for _, item := range p.Value {
			visit(item)
		}
		if p.Next == "" {
			return Ready
		}
		u, e := url.Parse(p.Next)
		if e != nil || u.User != nil || u.Scheme != "https" || u.Host != "graph.microsoft.com" || u.EscapedPath() != "/v1.0"+path || u.Fragment != "" || u.RawQuery == "" {
			return Unavailable
		}
		next = path + "?" + u.RawQuery
	}
	return Unavailable
}

type Destination struct {
	Kind        Kind
	ID          string `json:"-"`
	Read        State
	Eligibility State
}
type Check struct {
	Calendar, ToDo Destination
}

func (c *Client) Inspect(ctx context.Context) Check {
	return Check{c.resolve(ctx, Event), c.resolve(ctx, Task)}
}

func (c *Client) resolve(ctx context.Context, kind Kind) Destination {
	d := Destination{Kind: kind, Read: Unchecked, Eligibility: Unchecked}
	switch kind {
	case Event:
		var cal struct {
			ID      string
			CanEdit *bool
		}
		d.Read = c.call(ctx, http.MethodGet, calendars+"?$select=id,canEdit", nil, &cal)
		if d.Read != Ready {
			return d
		}
		if !validID(cal.ID) || cal.CanEdit == nil {
			d.Read = Unavailable
			return d
		}
		d.ID = cal.ID
		d.Eligibility = Denied
		if *cal.CanEdit {
			d.Eligibility = Ready
		}
	case Task:
		type list struct {
			ID, DisplayName   string
			IsOwner, IsShared *bool
		}
		var found []list
		d.Read = pages(ctx, c, lists, "?$select=id,displayName,isOwner,isShared", func(v list) {
			if v.DisplayName == "KAVALAN" {
				found = append(found, v)
			}
		})
		if d.Read != Ready {
			return d
		}
		switch len(found) {
		case 0:
			d.Eligibility = Missing
		case 1:
			v := found[0]
			if !validID(v.ID) || v.IsOwner == nil || v.IsShared == nil {
				d.Eligibility = Unavailable
				return d
			}
			d.ID = v.ID
			d.Eligibility = Denied
			if *v.IsOwner && !*v.IsShared {
				d.Eligibility = Ready
			}
		default:
			d.Eligibility = Ambiguous
		}
	default:
		d.Read = Invalid
	}
	return d
}
