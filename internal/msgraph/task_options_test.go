//go:build darwin || linux

package msgraph

import (
	"strings"
	"testing"
)

func TestTaskOptions(t *testing.T) {
	d := target(Task)
	path := d.path()
	const task = `{"id":"b","title":"fixture","status":"notStarted","@odata.etag":"v1"}`
	const due = `{"id":"a","title":"fixture","status":"inProgress","@odata.etag":"v2","dueDateTime":{"dateTime":"2032-02-29T00:00:00.0000000","timeZone":"Tokyo Standard Time"}}`
	first := step{"GET", path, 200, `{"value":[` + task + `],"@odata.nextLink":"` + origin + path + `?$skip=1"}`}
	t.Run("pages", func(t *testing.T) {
		c, _ := mock(t, listOK, first, step{"GET", path, 200, `{"value":[{"id":"done","status":"completed"},` + due + `]}`})
		options, state := c.TaskOptions(t.Context(), d)
		if state != Ready || len(options) != 2 || options[0].ID != "a" || options[0].Due != "2032-02-29" || options[0].Revision != "v2" || options[1].ID != "b" || options[1].Due != "" {
			t.Fatal(state, options)
		}
	})
	t.Run("empty", func(t *testing.T) {
		c, _ := mock(t, listOK, step{"GET", path, 200, `{"value":[]}`})
		if options, state := c.TaskOptions(t.Context(), d); state != Ready || options == nil || len(options) != 0 {
			t.Fatal(state, options)
		}
	})
	t.Run("shared", func(t *testing.T) {
		c, _ := mock(t, step{"GET", lists, 200, strings.Replace(listPage, "false", "true", 1)})
		if options, state := c.TaskOptions(t.Context(), d); state != Denied || options != nil {
			t.Fatal(state, options)
		}
	})
	for name, second := range map[string]string{
		"duplicate":        task,
		"bad date":         strings.Replace(due, "02-29", "02-30", 1),
		"missing revision": strings.Replace(due, "v2", "", 1),
		"unknown status":   strings.Replace(due, "inProgress", "futureValue", 1),
		"interrupted":      "",
	} {
		t.Run(name, func(t *testing.T) {
			last := step{"GET", path, 200, `{"value":[` + second + `]}`}
			if second == "" {
				last.code = 503
			}
			c, _ := mock(t, listOK, first, last)
			if options, state := c.TaskOptions(t.Context(), d); state != Unavailable || options != nil {
				t.Fatal(state, options)
			}
		})
	}
}
