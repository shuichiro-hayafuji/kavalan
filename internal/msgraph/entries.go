package msgraph

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan/application"
)

const Skipped = dayplan.Skipped

type Entry struct {
	OperationID, Title string
	Start, End         time.Time
	Due                string
}

type Result = dayplan.Result
type clock struct {
	DateTime string `json:"dateTime"`
	Zone     string `json:"timeZone"`
}

type note struct {
	Type    string `json:"contentType"`
	Content string `json:"content"`
}
type item struct {
	Cancelled     bool   `json:"isCancelled,omitempty"`
	ID            string `json:"id,omitempty"`
	Subject       string `json:"subject,omitempty"`
	Title         string `json:"title,omitempty"`
	TransactionID string `json:"transactionId,omitempty"`
	Start         *clock `json:"start,omitempty"`
	End           *clock `json:"end,omitempty"`
	Due           *clock `json:"dueDateTime,omitempty"`
	Body          *note  `json:"body,omitempty"`
}

var operation = regexp.MustCompile("^[a-zA-Z0-9_-]{16,64}$")

const layout = "2006-01-02T15:04:05"

func utc(t time.Time) *clock { return &clock{t.UTC().Format(layout), "UTC"} }

func (e Entry) payload(kind Kind) (item, bool) {
	if !operation.MatchString(e.OperationID) || strings.TrimSpace(e.Title) == "" || utf8.RuneCountInString(e.Title) > 200 || !utf8.ValidString(e.Title) || strings.ContainsAny(e.Title, "\r\n\x00") {
		return item{}, false
	}
	switch kind {
	case Event:
		if e.Due != "" || e.Start.IsZero() || !e.End.After(e.Start) || e.Start.Nanosecond() != 0 || e.End.Nanosecond() != 0 || e.Start.UTC().Year() < 1 || e.End.UTC().Year() > 9999 {
			return item{}, false
		}
		return item{Subject: e.Title, TransactionID: e.OperationID, Start: utc(e.Start), End: utc(e.End)}, true
	case Task:
		if !e.Start.IsZero() || !e.End.IsZero() {
			return item{}, false
		}
		task := item{Title: e.Title, Body: &note{"text", "[KAVALAN:" + e.OperationID + "]"}}
		if e.Due != "" {
			due, err := time.Parse(time.DateOnly, e.Due)
			if err != nil || due.Year() < 1 {
				return item{}, false
			}
			task.Due = utc(due)
		}
		return task, true
	}
	return item{}, false
}

func (d Destination) path() string {
	if d.Kind == Event {
		return "/me/calendars/" + url.PathEscape(d.ID) + "/events"
	}
	return lists + "/" + url.PathEscape(d.ID) + "/tasks"
}

func (d Destination) valid() bool {
	return (d.Kind == Event || d.Kind == Task) && validID(d.ID) && d.Read == Ready && d.Eligibility == Ready
}

func sameTime(a, b *clock) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Zone != "UTC" || b.Zone != "UTC" {
		return false
	}
	instant, err := time.Parse(layout, strings.TrimSuffix(a.DateTime, "Z"))
	return err == nil && instant.Nanosecond() == 0 && instant.Format(layout) == b.DateTime
}
func (i item) matchesOperation(want item) bool {
	if want.TransactionID != "" {
		return i.TransactionID == want.TransactionID
	}
	return i.Body != nil && want.Body != nil && strings.Contains(i.Body.Content, want.Body.Content)
}
func (i item) matches(want item) bool {
	if !validID(i.ID) || !i.matchesOperation(want) {
		return false
	}
	if want.TransactionID != "" {
		return !i.Cancelled && i.Subject == want.Subject && sameTime(i.Start, want.Start) && sameTime(i.End, want.End)
	}
	return i.Title == want.Title && sameTime(i.Due, want.Due)
}

// Create は確定済み1件を一度だけ送信する。再送判断は呼び出し側の操作記録に委ねる。
func (c *Client) Create(ctx context.Context, d Destination, e Entry) Result {
	return c.create(ctx, d, e, time.Now)
}
func (c *Client) create(ctx context.Context, d Destination, e Entry, now func() time.Time) Result {
	r := Result{Write: Unchecked, ReadBack: Unchecked}
	body, ok := e.payload(d.Kind)
	if !ok || !d.valid() {
		r.Write = Invalid
		return r
	}
	fresh := c.resolve(ctx, d.Kind)
	if fresh.Read != Ready {
		r.Write = fresh.Read
		return r
	}
	if fresh.Eligibility != Ready {
		r.Write = fresh.Eligibility
		return r
	}
	if fresh.ID != d.ID {
		r.Write = Mismatch
		return r
	}
	if application.Expired(d.Kind, e.Start, now()) {
		r.Write = Skipped
		return r
	}
	var created item
	status := c.call(ctx, http.MethodPost, d.path(), body, &created)
	if status != Ready {
		r.Write = status
		return r
	}
	if !validID(created.ID) {
		r.Write = Unknown
		return r
	}
	r.Write = Confirmed
	r.ExternalID = created.ID
	r.ReadBack = c.Verify(ctx, d, e, created.ID)
	return r
}

// Verify は登録先と外部IDを指定して内容を再取得する。結果不明時に新規登録しない。
func (c *Client) Verify(ctx context.Context, d Destination, e Entry, id string) State {
	want, ok := e.payload(d.Kind)
	if !ok || !d.valid() || !validID(id) {
		return Invalid
	}
	var got item
	status := c.call(ctx, http.MethodGet, d.path()+"/"+url.PathEscape(id), nil, &got)
	if status != Ready {
		return status
	}
	if got.ID != id || !got.matches(want) {
		return Mismatch
	}
	return Confirmed
}

// Find は作成応答を失った場合の照合専用。検索に現れないだけでは未登録と断定しない。
func (c *Client) Find(ctx context.Context, d Destination, e Entry) (string, State) {
	want, ok := e.payload(d.Kind)
	if !ok || !d.valid() {
		return "", Invalid
	}
	fields := "id,title,body,dueDateTime"
	if d.Kind == Event {
		fields = "id,subject,transactionId,start,end,isCancelled"
	}
	var match item
	count := 0
	state := pages(ctx, c, d.path(), "?$select="+fields, func(v item) {
		if v.matchesOperation(want) {
			match = v
			count++
		}
	})
	if state != Ready {
		return "", state
	}
	if count > 1 {
		return "", Ambiguous
	}
	if count == 0 {
		return "", Unknown
	}
	if !match.matches(want) {
		return "", Mismatch
	}
	return match.ID, c.Verify(ctx, d, e, match.ID)
}
