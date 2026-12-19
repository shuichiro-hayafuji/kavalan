package msgraph

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	cal         = `{"id":"calendar-private","canEdit":true}`
	privateList = `{"id":"list-private","displayName":"KAVALAN","isOwner":true,"isShared":false}`
	listPage    = `{"value":[` + privateList + `]}`
	marker      = "operation-test-0001"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type step struct {
	method, path string
	code         int
	data         string
}

func mock(t *testing.T, steps ...step) (*Client, *[]string) {
	t.Helper()
	c := New("test-token")
	bodies := []string{}
	n := 0
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		t.Helper()
		if n >= len(steps) {
			t.Fatalf("unexpected request %s", r.Method)
		}
		s := steps[n]
		n++
		if r.Method != s.method || r.URL.Scheme != "https" || r.URL.Host != "graph.microsoft.com" || r.URL.Path != "/v1.0"+s.path || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatal("route or auth", n)
		}
		if r.Method == "DELETE" && r.Header.Get("If-Match") != "v1" || r.Method != "DELETE" && r.Header.Get("If-Match") != "" {
			t.Fatal("版の指定", n)
		}
		if r.Method == "POST" {
			b, err := io.ReadAll(r.Body)
			if err != nil || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("request body")
			}
			bodies = append(bodies, string(b))
		}
		if s.code == 0 {
			return nil, errors.New("lost response")
		}
		h := http.Header{}
		if s.code == 302 {
			h.Set("Location", "https://example.invalid/")
		}
		return &http.Response{StatusCode: s.code, Header: h, Body: io.NopCloser(strings.NewReader(s.data)), Request: r}, nil
	})
	t.Cleanup(func() {
		if n != len(steps) {
			t.Errorf("requests: %d want %d", n, len(steps))
		}
	})
	return c, &bodies
}
func TestDiscovery(t *testing.T) {
	ctx := context.Background()
	if c := New("").Inspect(ctx); c.Calendar.Read != SignIn || c.ToDo.Read != SignIn {
		t.Fatal(c)
	}
	next := origin + lists + "?$skiptoken=next"
	for _, tc := range []struct {
		first, last    string
		read, eligible State
	}{
		{listPage, "", Ready, Ready},
		{`{"value":[]}`, "", Ready, Missing},
		{strings.Replace(listPage, "false", "true", 1), "", Ready, Denied},
		{strings.Replace(listPage, "true", "false", 1), "", Ready, Denied},
		{`{"value":[],"@odata.nextLink":"` + next + `"}`, listPage, Ready, Ready},
		{`{"value":[` + privateList + `],"@odata.nextLink":"` + next + `"}`, listPage, Ready, Ambiguous},
		{`{"value":[` + privateList + `],"@odata.nextLink":"https://example.invalid/path"}`, "", Unavailable, Unchecked},
		{`{"value":[],"@odata.nextLink":"` + origin + `/me/messages?$top=5"}`, "", Unavailable, Unchecked},
		{`{"value":[],"@odata.nextLink":"` + next + `"}`, `{"value":[],"@odata.nextLink":"` + next + `"}`, Unavailable, Unchecked},
		{`{"value":null}`, "", Unavailable, Unchecked},
	} {
		steps := []step{{"GET", calendars, 200, cal}, {"GET", lists, 200, tc.first}}
		if tc.last != "" {
			steps = append(steps, step{"GET", lists, 200, tc.last})
		}
		c, _ := mock(t, steps...)
		got := c.Inspect(ctx)
		if got.Calendar.Eligibility != Ready || got.ToDo.Read != tc.read || got.ToDo.Eligibility != tc.eligible {
			t.Fatal(got)
		}
		b, _ := json.Marshal(got)
		if strings.Contains(string(b), "private") {
			t.Fatal("report exposed an id")
		}
	}
	for _, code := range []int{401, 403, 429, 500, 302} {
		c, _ := mock(t, step{"GET", calendars, code, ""}, step{"GET", lists, 200, listPage})
		got := c.Inspect(ctx)
		if got.Calendar.Read == Ready || got.Calendar.Eligibility != Unchecked || got.ToDo.Eligibility != Ready {
			t.Fatal(got)
		}
	}
}
func target(k Kind) Destination {
	id := "list-private"
	if k == Event {
		id = "calendar-private"
	}
	return Destination{k, id, Ready, Ready}
}
func sample(k Kind) Entry {
	e := Entry{OperationID: marker, Title: "架空の記録"}
	if k == Event {
		e.Start = time.Date(2032, 2, 29, 8, 0, 0, 0, time.FixedZone("JST", 9*3600))
		e.End = e.Start.Add(time.Hour)
	}
	return e
}
func TestCreateAndReadBack(t *testing.T) {
	for _, tc := range []struct {
		k   Kind
		due string
	}{
		{Event, ""}, {Task, ""}, {Task, "2032-02-29"},
	} {
		d, e := target(tc.k), sample(tc.k)
		e.Due = tc.due
		first := step{"GET", lists, 200, listPage}
		if tc.k == Event {
			first = step{"GET", calendars, 200, cal}
		}
		expected, ok := e.payload(tc.k)
		if !ok {
			t.Fatal(e)
		}
		expected.ID = "object-private"
		if tc.k == Event {
			expected.Start.DateTime += ".0000000"
		}
		data, _ := json.Marshal(expected)
		c, bodies := mock(t, first, step{"POST", d.path(), 201, `{"id":"object-private"}`}, step{"GET", d.path() + "/object-private", 200, string(data)})
		got := c.Create(context.Background(), d, e)
		if got.Write != Confirmed || got.ReadBack != Confirmed || got.ExternalID != "object-private" || len(*bodies) != 1 {
			t.Fatal(got)
		}
		payload := (*bodies)[0]
		if tc.k == Task {
			if strings.Contains(payload, "dueDateTime") != (tc.due != "") || !strings.Contains(payload, "[KAVALAN:"+marker+"]") || strings.Contains(payload, "start") {
				t.Fatal(payload)
			}
		} else if !strings.Contains(payload, "2032-02-28T23:00:00") || !strings.Contains(payload, "transactionId") || strings.Contains(payload, "attendees") {
			t.Fatal(payload)
		}
		report, _ := json.Marshal(got)
		if strings.Contains(string(report), "private") {
			t.Fatal("external id")
		}
	}
}
func TestRejectedBeforeWrite(t *testing.T) {
	ctx := context.Background()
	d, e := target(Event), sample(Event)
	c, _ := mock(t)
	e.End = e.Start
	if c.Create(ctx, d, e).Write != Invalid {
		t.Fatal("zero duration")
	}
	e = sample(Task)
	e.Due = "2031-02-29"
	if c.Create(ctx, target(Task), e).Write != Invalid {
		t.Fatal("invalid due")
	}
	for _, tc := range []struct {
		body string
		want State
	}{
		{strings.Replace(cal, "true", "false", 1), Denied},
		{strings.Replace(cal, "calendar-private", "changed", 1), Mismatch},
		{`{"id":"../","canEdit":true}`, Unavailable},
	} {
		c, _ := mock(t, step{"GET", calendars, 200, tc.body})
		if got := c.Create(ctx, d, sample(Event)); got.Write != tc.want || got.ReadBack != Unchecked {
			t.Fatal(got)
		}
	}
}
func TestFailureAndLostResponse(t *testing.T) {
	ctx := context.Background()
	d, e := target(Task), sample(Task)
	for _, tc := range []struct {
		code  int
		state State
	}{{0, Unknown}, {503, Unknown}, {401, SignIn}, {403, Denied}, {201, Unknown}, {429, Unavailable}} {
		c, _ := mock(t, step{"GET", lists, 200, listPage}, step{"POST", d.path(), tc.code, "{}"})
		if got := c.Create(ctx, d, e); got.Write != tc.state || got.ReadBack != Unchecked {
			t.Fatal(got)
		}
	}
	for _, tc := range []struct {
		code  int
		body  string
		state State
	}{
		{403, "", Denied}, {404, "", Missing}, {200, `{"id":"x","title":"changed"}`, Mismatch}, {200, `{"id":"x","title":"架空の記録","body":{"content":"[KAVALAN:operation-test-0001]"},"dueDateTime":{"timeZone":"UTC","dateTime":"2032-03-01T00:00:00"}}`, Mismatch},
	} {
		c, _ := mock(t, step{"GET", lists, 200, listPage}, step{"POST", d.path(), 201, `{"id":"x"}`}, step{"GET", d.path() + "/x", tc.code, tc.body})
		if got := c.Create(ctx, d, e); got.Write != Confirmed || got.ReadBack != tc.state || got.ExternalID != "x" {
			t.Fatal(got)
		}
	}
	for _, kind := range []Kind{Task, Event} {
		d, e := target(kind), sample(kind)
		v, _ := e.payload(kind)
		v.ID = "found"
		b, _ := json.Marshal(v)
		c, _ := mock(t, step{"GET", d.path(), 200, `{"value":[` + string(b) + `]}`}, step{"GET", d.path() + "/found", 200, string(b)})
		if id, status := c.Find(ctx, d, e); status != Confirmed || id != "found" {
			t.Fatal(status)
		}
		c, _ = mock(t, step{"GET", d.path(), 200, `{"value":[]}`})
		if _, status := c.Find(ctx, d, e); status != Unknown {
			t.Fatal(status)
		}
		c, _ = mock(t, step{"GET", d.path(), 200, `{"value":[` + string(b) + "," + string(b) + `]}`})
		if _, status := c.Find(ctx, d, e); status != Ambiguous {
			t.Fatal(status)
		}
	}
}

func TestExpiredGraphGrant(t *testing.T) {
	never := transport(func(*http.Request) (*http.Response, error) { t.Fatal("expired request"); return nil, nil })
	if NewExpiring("token", time.Time{}, never) != nil || NewExpiring("token", time.Now().Add(time.Hour), nil) != nil {
		t.Fatal("missing expiry or transport")
	}
	c := NewExpiring("token", time.Now().Add(time.Hour), never)
	c.expires = time.Now().Add(-time.Minute)
	for _, method := range []string{"GET", "POST", "DELETE"} {
		if got := c.callWithRevision(t.Context(), method, "/me/calendar", nil, nil, "v1"); got != SignIn {
			t.Fatal(got)
		}
	}
}
