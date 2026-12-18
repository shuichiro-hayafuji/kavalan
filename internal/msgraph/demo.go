//go:build darwin || linux

package msgraph

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

// NewDemo はデモ用の架空の保存先を作る。実際のネットワークとファイルを使わない。
func NewDemo() (*Queue, *Client, Check) {
	c := New("demo-only")
	c.http.Transport = &simulation{items: map[string]json.RawMessage{}}
	q := &Queue{now: time.Now, demo: &memoryJournal{}}
	return q, c, Check{Destination{Event, "calendar", Ready, Ready}, Destination{Task, "tasks", Ready, Ready}}
}

type memoryJournal struct {
	mu   sync.Mutex
	data []byte
}

func (m *memoryJournal) locked(fn func(*journal, func() error) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := journal{Version: 1, Batches: map[string]*record{}}
	if len(m.data) > 0 && json.Unmarshal(m.data, &j) != nil {
		return ErrJournal
	}
	return fn(&j, func() error {
		b, e := json.Marshal(j)
		if e != nil || len(b) > maxJournal {
			return ErrJournal
		}
		m.data = b
		return nil
	})
}

type simulation struct {
	mu    sync.Mutex
	items map[string]json.RawMessage
}

func (s *simulation) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/v1.0")
	status := 404
	var body []byte
	switch {
	case r.Method == "GET" && path == calendars:
		status = 200
		body = []byte(`{"id":"calendar","canEdit":true}`)
	case r.Method == "GET" && path == lists:
		status = 200
		body = []byte(`{"value":[{"id":"tasks","displayName":"KAVALAN","isOwner":true,"isShared":false}]}`)
	case r.Method == "POST" && (path == "/me/calendars/calendar/events" || path == lists+"/tasks/tasks"):
		var v item
		if json.NewDecoder(r.Body).Decode(&v) != nil {
			return nil, ErrConflict
		}
		v.ID = digest(v)
		var statusName string
		if path == lists+"/tasks/tasks" {
			statusName = "notStarted"
		}
		body, _ = json.Marshal(struct {
			Status string `json:"status,omitempty"`
			item
			Revision string `json:"@odata.etag"`
		}{statusName, v, "demo-" + v.ID})
		s.items[path+"/"+v.ID] = body
		status = 201
	case r.Method == "DELETE" && strings.HasPrefix(path, lists+"/tasks/tasks/") && s.items[path] != nil:
		var stored struct {
			Revision string `json:"@odata.etag"`
		}
		if json.Unmarshal(s.items[path], &stored) != nil || stored.Revision == "" || stored.Revision != r.Header.Get("If-Match") {
			status = http.StatusPreconditionFailed
			break
		}
		delete(s.items, path)
		status = 204
	case r.Method == "GET" && (path == "/me/calendars/calendar/events" || path == lists+"/tasks/tasks"):
		values := []json.RawMessage{}
		for key, item := range s.items {
			if strings.HasPrefix(key, path+"/") {
				values = append(values, item)
			}
		}
		body, _ = json.Marshal(map[string]any{"value": values})
		status = 200
	case r.Method == "GET" && s.items[path] != nil:
		status = 200
		body = s.items[path]
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

// DemoTasks は予定化する模擬タスクの選択専用。実アカウントでは使用できない。
type DemoTask = dayplan.TaskOption

func (c *Client) DemoTasks() []DemoTask {
	s, ok := c.http.Transport.(*simulation)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []DemoTask{}
	for path, data := range s.items {
		if !strings.HasPrefix(path, lists+"/tasks/tasks/") {
			continue
		}
		var v struct {
			item
			Revision string `json:"@odata.etag"`
		}
		if json.Unmarshal(data, &v) != nil {
			continue
		}
		t := DemoTask{ID: v.ID, Title: v.Title, Revision: v.Revision}
		if v.Due != nil {
			t.Due = strings.SplitN(v.Due.DateTime, "T", 2)[0]
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Title == out[j].Title {
			return out[i].ID < out[j].ID
		}
		return out[i].Title < out[j].Title
	})
	return out
}
