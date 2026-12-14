//go:build darwin || linux

package msgraph

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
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
		body, _ = json.Marshal(v)
		s.items[path+"/"+v.ID] = body
		status = 201
	case r.Method == "GET" && s.items[path] != nil:
		status = 200
		body = s.items[path]
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, Request: r}, nil
}
