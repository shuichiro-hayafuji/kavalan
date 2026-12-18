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

func TestTaskRetryAfterRestart(t *testing.T) {
	for _, state := range []State{Unchecked, Failed} {
		q, b := fixture(t, Task)
		list := target(Task)
		b.Entries[0].OperationID = b.Key
		b.Entries[0].Due = "2032-02-29"
		if err := q.Confirm(b); err != nil {
			t.Fatal(err)
		}
		if state == Failed {
			resume(t, q, b, listOK, step{"POST", list.path(), 403, ""})
		}
		q, err := OpenQueue(q.dir)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := q.TaskHistory(list)
		if err != nil || len(rows) != 1 || rows[0].Outcome != state {
			t.Fatal(err, rows)
		}
		row := rows[0]
		noCalls, _ := mock(t)
		for _, change := range []func(*TaskReceipt){
			func(v *TaskReceipt) { v.Key = "other-operation" },
			func(v *TaskReceipt) { v.Title = "changed" },
			func(v *TaskReceipt) { v.Due = "" },
			func(v *TaskReceipt) { v.Outcome = Unknown },
		} {
			stale := row
			change(&stale)
			if q.RetryTask(t.Context(), noCalls, list, stale) != ErrConflict {
				t.Fatal("stale task")
			}
		}
		c, posts := mock(t, listOK, listOK, step{"POST", list.path(), 0, ""})
		if err := q.RetryTask(t.Context(), c, list, row); err != nil || len(*posts) != 1 {
			t.Fatal(err)
		}
		if q.RetryTask(t.Context(), noCalls, list, row) != ErrConflict {
			t.Fatal("unknown task resent")
		}
		rows, err = q.TaskHistory(list)
		if err != nil || len(rows) != 1 || rows[0].Outcome != Unknown || rows[0].Key != row.Key || rows[0].Due != row.Due {
			t.Fatal(err, rows)
		}
	}
}
