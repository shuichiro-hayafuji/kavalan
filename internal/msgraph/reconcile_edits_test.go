//go:build darwin || linux

package msgraph

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExternalEditsDuringRecovery(t *testing.T) {
	for _, tc := range []struct {
		name        string
		kind        Kind
		due, change string
		want        State
	}{
		{"calendar time", Event, "", `"start":{"dateTime":"2032-03-01T00:00:00","timeZone":"UTC"}`, Mismatch},
		{"calendar cancelled", Event, "", `"isCancelled":true`, Mismatch},
		{"title", Task, "", `"title":"別の架空タスク"`, Mismatch},
		{"added deadline", Task, "", `"dueDateTime":{"dateTime":"2032-03-01T00:00:00","timeZone":"UTC"}`, Mismatch},
		{"removed deadline", Task, "2032-02-29", `"dueDateTime":null`, Mismatch},
		{"completed by owner", Task, "2032-02-29", `"status":"completed"`, Confirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, b := fixture(t, tc.kind)
			b.Entries[0].Due = tc.due
			path := target(tc.kind).path()
			first := listOK
			if tc.kind == Event {
				first = calendarOK
			}
			data := result(b.Entries[0], tc.kind)
			r := resume(t, q, b, first, step{"POST", path, 201, data}, step{"GET", path + "/external", 503, ""})
			if r.Writes[0].Outcome != Unknown {
				t.Fatal(r)
			}
			var edited map[string]json.RawMessage
			if json.Unmarshal([]byte(data), &edited) != nil || json.Unmarshal([]byte("{"+tc.change+"}"), &edited) != nil {
				t.Fatal("fixture")
			}
			raw, _ := json.Marshal(edited)
			get := step{"GET", path + "/external", 200, string(raw)}
			for i := 0; i < 2; i++ {
				var calls []step
				if i == 0 || tc.want == Mismatch {
					calls = []step{get}
				}
				r = resume(t, q, b, calls...)
				if len(r.Writes) != 1 || r.Writes[0].Detail != tc.want {
					t.Fatal(r)
				}
				if tc.want == Mismatch && r.Writes[0].Outcome != Unknown || tc.want == Confirmed && r.Writes[0].Outcome != Confirmed {
					t.Fatal(r)
				}
				if tc.kind == Event && r.Deletes[0] != Unchecked {
					t.Fatal("cancelled event triggered deletion")
				}
			}
		})
	}
}

func TestCancelledAfterLostResponse(t *testing.T) {
	q, b := fixture(t, Event)
	path := target(Event).path()
	r := resume(t, q, b, calendarOK, step{"POST", path, 0, ""})
	if r.Writes[0].Outcome != Unknown {
		t.Fatal(r)
	}
	data := strings.TrimSuffix(result(b.Entries[0], Event), "}") + `,"isCancelled":true}`
	r = resume(t, q, b, step{"GET", path, 200, `{"value":[` + data + `]}`})
	if r.Writes[0].Outcome != Unknown || r.Writes[0].Detail != Mismatch || r.Deletes[0] != Unchecked {
		t.Fatal(r)
	}
}

func TestCancellationBeforeCleanupRetry(t *testing.T) {
	q, b := fixture(t, Event)
	path := target(Event).path()
	data := result(b.Entries[0], Event)
	verify := step{"GET", path + "/external", 200, data}
	first := resume(t, q, b, calendarOK, step{"POST", path, 201, data}, verify, step{"GET", lists, 403, ""})
	if first.Writes[0].Outcome != Confirmed || first.Deletes[0] != Denied {
		t.Fatal(first)
	}
	verify.data = strings.TrimSuffix(data, "}") + `,"isCancelled":true}`
	for i := 0; i < 2; i++ {
		r := resume(t, q, b, verify)
		if r.Writes[0].Detail != Mismatch || r.Deletes[0] != Denied {
			t.Fatal(r)
		}
	}
}
