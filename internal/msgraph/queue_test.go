//go:build darwin || linux

package msgraph

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	calendarOK = step{"GET", calendars, 200, cal}
	listOK     = step{"GET", lists, 200, listPage}
	sourcePath = target(Task).path() + "/source"
	original   = step{"GET", sourcePath, 200, `{"id":"source","title":"fixture","@odata.etag":"v1"}`}
)

func fixture(t *testing.T, k Kind) (*Queue, Batch) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	q, err := InitQueue(dir)
	if err != nil {
		t.Fatal(err)
	}
	b := Batch{Key: "batch-0123456789", Kind: k, TargetID: target(k).ID, Entries: []Entry{sample(k)}}
	if k == Event {
		b.Remove = []Removal{{target(Task).ID, "source", "fixture", "v1"}}
	}
	return q, b
}
func resume(t *testing.T, q *Queue, b Batch, steps ...step) Report {
	t.Helper()
	if err := q.Confirm(b); err != nil {
		t.Fatal(err)
	}
	c, _ := mock(t, steps...)
	r, err := q.Resume(context.Background(), c, b.Key)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func result(e Entry, k Kind) string {
	v, _ := e.payload(k)
	v.ID = "external"
	data, _ := json.Marshal(v)
	return string(data)
}
func TestRecoverLostWrite(t *testing.T) {
	for _, k := range []Kind{Event, Task} {
		q, b := fixture(t, k)
		b.Remove = nil
		path := target(k).path()
		get := calendarOK
		if k == Task {
			get = listOK
		}
		first := resume(t, q, b, get, step{"POST", path, 0, ""})
		if first.Writes[0].Outcome != Unknown {
			t.Fatal(first)
		}
		reopened, err := OpenQueue(q.dir)
		if err != nil {
			t.Fatal(err)
		}
		reopened.now = func() time.Time { return sample(Event).End }
		waiting := resume(t, reopened, b, step{"GET", path, 200, `{"value":[]}`})
		if waiting.Writes[0].Outcome != Unknown {
			t.Fatal(waiting)
		}
		data := result(b.Entries[0], k)
		done := resume(t, reopened, b, step{"GET", path, 200, `{"value":[` + data + `]}`}, step{"GET", path + "/external", 200, data})
		if done.Writes[0].Outcome != Confirmed || resume(t, q, b).Writes[0].Outcome != Confirmed {
			t.Fatal(done)
		}
	}
}
func TestKnownIDDoesNotRetry(t *testing.T) {
	q, b := fixture(t, Event)
	path := target(Event).path()
	data := result(b.Entries[0], Event)
	first := resume(t, q, b, calendarOK, step{"POST", path, 201, data}, step{"GET", path + "/external", 401, ""})
	if !first.NeedsLogin || first.Writes[0].Outcome != Unknown || first.Deletes[0] != Unchecked {
		t.Fatal(first)
	}
	reports, err := q.Reports()
	raw, _ := json.Marshal(reports)
	if err != nil || !reports[b.Key].NeedsLogin || strings.Contains(string(raw), "external") || strings.Contains(string(raw), b.Entries[0].Title) {
		t.Fatal(err)
	}
	hold := resume(t, q, b, step{"GET", path + "/external", 404, ""})
	if hold.Writes[0].Outcome != Unknown || hold.Deletes[0] != Unchecked {
		t.Fatal(hold)
	}
	done := resume(t, q, b, step{"GET", path + "/external", 200, data}, listOK, original, step{"DELETE", sourcePath, 204, ""})
	if done.NeedsLogin || done.Deletes[0] != Confirmed {
		t.Fatal(done)
	}
	resume(t, q, b)
}
func TestFailedRetryAndMixedCleanup(t *testing.T) {
	q, b := fixture(t, Event)
	next := sample(Event)
	next.OperationID += "2"
	next.Start = next.End
	next.End = next.Start.Add(time.Hour)
	b.Entries = append(b.Entries, next)
	path := target(Event).path()
	fail := resume(t, q, b, step{"GET", calendars, 401, ""}, calendarOK, step{"POST", path, 429, ""})
	if !fail.NeedsLogin || fail.Writes[1].Outcome != Failed || fail.Deletes[0] != Unchecked {
		t.Fatal(fail)
	}
	q.now = func() time.Time { return b.Entries[0].Start }
	data := result(next, Event)
	r := resume(t, q, b, calendarOK, step{"POST", path, 201, data}, step{"GET", path + "/external", 200, data}, listOK, original, step{"DELETE", sourcePath, 0, ""})
	if r.Writes[0].Outcome != Skipped || r.Writes[1].Outcome != Confirmed || r.Deletes[0] != Unknown {
		t.Fatal(r)
	}
	if resume(t, q, b, step{"GET", path + "/external", 200, data}, listOK, step{"GET", sourcePath, 404, ""}).Deletes[0] != Confirmed {
		t.Fatal("lost delete")
	}
}
func TestDeadlineDuringDiscovery(t *testing.T) {
	q, b := fixture(t, Event)
	n := 0
	q.now = func() time.Time {
		n++
		if n == 1 {
			return b.Entries[0].Start.Add(-time.Minute)
		}
		return b.Entries[0].Start
	}
	changed := original
	changed.data = strings.Replace(changed.data, "v1", "v2", 1)
	r := resume(t, q, b, calendarOK, listOK, changed)
	if r.Writes[0].Outcome != Skipped || r.Deletes[0] != Mismatch {
		t.Fatal(r)
	}
	if resume(t, q, b, listOK, original, step{"DELETE", sourcePath, 204, ""}).Deletes[0] != Confirmed {
		t.Fatal("cleanup")
	}
}
func TestJournalIntegrity(t *testing.T) {
	q, b := fixture(t, Task)
	if q.Confirm(b) != nil || q.Confirm(b) != nil {
		t.Fatal("confirm")
	}
	other := b
	other.Key += "2"
	if q.Confirm(other) != ErrConflict {
		t.Fatal("reused operation")
	}
	b.Entries[0].Title += "2"
	if q.Confirm(b) != ErrConflict {
		t.Fatal("different data")
	}
	other.Remove = []Removal{{}}
	if q.Confirm(other) != ErrConflict {
		t.Fatal("task cleanup")
	}
	if _, err := InitQueue(q.dir); err == nil {
		t.Fatal("overwrite")
	}
	err := q.locked(false, func(j *journal, save func() error) error {
		if _, e := OpenQueue(q.dir); e == nil {
			t.Fatal("concurrent")
		}
		j.Batches[b.Key].Writes[0] = progress{Outcome: Unknown, Detail: Unknown}
		return save()
	})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := mock(t, step{"GET", target(Task).path(), 200, `{"value":[]}`})
	if r, e := q.Resume(context.Background(), c, b.Key); e != nil || r.Writes[0].Outcome != Unknown {
		t.Fatal(e)
	}
	path := filepath.Join(q.dir, "journal")
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), "test-token") {
		t.Fatal("journal")
	}
	raw[0] ^= 1
	if os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := OpenQueue(q.dir); err == nil {
		t.Fatal("corrupt")
	}
}

func TestRemovalRevisionConflict(t *testing.T) {
	q, b := fixture(t, Event)
	q.now = func() time.Time { return b.Entries[0].End }
	r := resume(t, q, b, listOK, original, step{"DELETE", sourcePath, 412, ""})
	if r.Writes[0].Outcome != Skipped || r.Deletes[0] != Mismatch {
		t.Fatal(r)
	}
	changed := original
	changed.data = strings.Replace(changed.data, "v1", "v2", 1)
	if got := resume(t, q, b, listOK, changed); got.Deletes[0] != Mismatch {
		t.Fatal(got)
	}
	for _, revision := range []string{"*", " * ", "v1, v2", "v1\r\n", " v1"} {
		b.Remove[0].Revision = revision
		if b.valid() {
			t.Fatal("版指定が不正")
		}
	}
}

// 二端末が同じ操作を再送し、最初の端末が登録応答を受け取れなかった場合を再現する。
func TestTwoDeviceReplay(t *testing.T) {
	phone, b := fixture(t, Event)
	pc, err := OpenQueue(phone.dir)
	if err != nil {
		t.Fatal(err)
	}
	path := target(Event).path()
	first := resume(t, phone, b, calendarOK, step{"POST", path, 0, ""})
	if first.Writes[0].Outcome != Unknown || first.Deletes[0] != Unchecked {
		t.Fatal(first)
	}
	second := resume(t, pc, b, step{"GET", path, 200, `{"value":[]}`})
	if second.Writes[0].Outcome != Unknown || second.Deletes[0] != Unchecked {
		t.Fatal(second)
	}
	data := result(b.Entries[0], Event)
	done := resume(t, phone, b, step{"GET", path, 200, `{"value":[` + data + `]}`}, step{"GET", path + "/external", 200, data}, listOK, original, step{"DELETE", sourcePath, 204, ""})
	if done.Writes[0].Outcome != Confirmed || done.Deletes[0] != Confirmed {
		t.Fatal(done)
	}
	if final := resume(t, pc, b); final.Writes[0].Outcome != Confirmed || final.Deletes[0] != Confirmed {
		t.Fatal(final)
	}
}
