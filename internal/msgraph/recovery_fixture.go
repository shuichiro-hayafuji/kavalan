//go:build postgreschecks

package msgraph

import (
	"errors"
	"net/http"
	"strings"
)

// RecoveryFixture はネットワークを使わず、初回の予定は登録後に応答を失い、タスクは登録前に拒否する。
type RecoveryFixture struct {
	demo                   *simulation
	Events, Tasks, Deletes int
	FailNextOptions        bool
}

func (c *Client) InterruptDemo() *RecoveryFixture {
	f := &RecoveryFixture{demo: c.http.Transport.(*simulation)}
	c.http.Transport = f
	return f
}

func (f *RecoveryFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.FailNextOptions && r.Method == http.MethodGet && r.URL.Path == "/v1.0/me/todo/lists/tasks/tasks" {
		f.FailNextOptions = false
		return nil, errors.New("task list unavailable")
	}
	if r.Method == http.MethodDelete {
		f.Deletes++
	}
	if r.Method == http.MethodPost {
		if strings.HasSuffix(r.URL.Path, "/events") {
			f.Events++
			if f.Events == 1 {
				res, err := f.demo.RoundTrip(r)
				if err != nil {
					return nil, err
				}
				res.Body.Close()
				return nil, errors.New("response lost")
			}
		} else {
			f.Tasks++
			if f.Tasks == 1 {
				return &http.Response{StatusCode: 403, Body: http.NoBody, Request: r}, nil
			}
		}
	}
	return f.demo.RoundTrip(r)
}

func (f *RecoveryFixture) Remaining() []DemoTask {
	return (&Client{http: &http.Client{Transport: f.demo}}).DemoTasks()
}
