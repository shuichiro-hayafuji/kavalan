//go:build darwin || linux

package msgraph

import "testing"

func TestTaskHistoryAfterRestart(t *testing.T) {
	q, b := fixture(t, Task)
	list := target(Task)
	path := list.path()
	b.Entries[0].OperationID = b.Key
	if err := q.Confirm(b); err != nil {
		t.Fatal(err)
	}
	noCalls, _ := mock(t)
	check := func(want State) {
		t.Helper()
		rows, err := q.TaskHistory(list)
		if err != nil || len(rows) != 1 || rows[0] != (TaskReceipt{b.Key, b.Entries[0].Title, b.Entries[0].Due, want}) {
			t.Fatal(rows, err)
		}
	}
	check(Unchecked)
	if q.CheckTask(t.Context(), noCalls, list, b.Key) != ErrConflict {
		t.Fatal("sent unchecked task")
	}
	resume(t, q, b, listOK, step{"POST", path, 0, ""})
	reopened, err := OpenQueue(q.dir)
	if err != nil {
		t.Fatal(err)
	}
	q = reopened
	check(Unknown)
	other := list
	other.ID = "other"
	if rows, err := q.TaskHistory(other); err != nil || len(rows) != 0 || q.CheckTask(t.Context(), noCalls, other, b.Key) != ErrConflict {
		t.Fatal("cross-list history")
	}
	data := result(b.Entries[0], Task)
	for _, row := range []string{"", data} {
		steps := []step{listOK, {"GET", path, 200, `{"value":[` + row + `]}`}}
		if row != "" {
			steps = append(steps, step{"GET", path + "/external", 200, data})
		}
		c, posts := mock(t, steps...)
		if err := q.CheckTask(t.Context(), c, list, b.Key); err != nil || len(*posts) != 0 {
			t.Fatal(err, *posts)
		}
		if row == "" {
			check(Unknown)
		}
	}
	check(Confirmed)
	if err := q.CheckTask(t.Context(), noCalls, list, b.Key); err != nil {
		t.Fatal(err)
	}
	if err := q.locked(false, func(j *journal, save func() error) error {
		j.Days = map[string]confirmedDay{"day": {Keys: []string{b.Key}}}
		return save()
	}); err != nil {
		t.Fatal(err)
	}
	if rows, err := q.TaskHistory(list); err != nil || len(rows) != 0 || q.CheckTask(t.Context(), noCalls, list, b.Key) != ErrConflict {
		t.Fatal("day task exposed")
	}
}
