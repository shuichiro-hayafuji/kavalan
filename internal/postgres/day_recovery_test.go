//go:build postgreschecks

package postgres

import (
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func TestDayRecoveryAfterReconnect(t *testing.T) {
	const schema = "day_recovery"
	ctx := t.Context()
	if e := Migrate(ctx, database(t, schema)); e != nil {
		t.Fatal(e)
	}
	pool := testPool(t, schema)
	ledger := NewLedger(pool, owner)
	seed := sampleBook()
	openBook(t, ledger, &seed)
	q, err := msgraph.OpenStoredQueue(ledger)
	if err != nil {
		t.Fatal(err)
	}
	_, client, targets := msgraph.NewDemo()
	for _, name := range []string{"linked", "untouched"} {
		result := client.Create(ctx, targets.ToDo, msgraph.Entry{OperationID: "fixture-task-" + name, Title: name})
		if result.ReadBack != msgraph.Confirmed {
			t.Fatal(result)
		}
	}
	original := client.DemoTasks()
	if len(original) != 2 {
		t.Fatal("setup")
	}
	src := original[0]
	date := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	slot := dayplan.Slot{Start: 480, End: 540}
	draft := msgraph.DayDraft{Key: "recover-day-fixture", Calendar: targets.Calendar, List: targets.ToDo,
		Day: dayplan.Day{Date: date, Free: []dayplan.Slot{slot}, Activities: []dayplan.Activity{
			{ID: "read", Title: "new", Priority: dayplan.Medium, Minutes: 30},
			{ID: "walk", Title: src.Title, Priority: dayplan.Low, Minutes: 30},
			{ID: "change", Title: "activity", Priority: dayplan.Low, Optional: true, Minutes: 60},
		}},
		Selected: []string{"change"}, Edits: &[]dayplan.Placement{{ID: "change", Slot: slot}}, Keep: map[string]bool{"read": true},
		Sources: map[string][]dayplan.Source{"walk": {{ListID: targets.ToDo.ID, TaskID: src.ID, Title: src.Title, Revision: src.Revision}}},
	}
	preview, e := draft.Preview()
	if e != nil || q.ConfirmDay(ctx, client, draft, preview.Digest) != nil {
		t.Fatal("confirm", e)
	}
	f := client.InterruptDemo()
	if err := q.ResumeDay(ctx, client, targets, draft.Key, preview.Digest); err != nil {
		t.Fatal(err)
	}
	pool.Close()
	pool = testPool(t, schema)
	q, err = msgraph.OpenStoredQueue(NewLedger(pool, owner))
	if err != nil {
		t.Fatal(err)
	}
	days, err := q.Days()
	d := days[draft.Key]
	if err != nil || d.Tasks == nil || d.Events.Writes[0].Outcome != msgraph.Unknown || d.Tasks.Writes[0].Outcome != msgraph.Failed || d.Tasks.Writes[0].Detail != msgraph.Denied || f.Deletes != 0 {
		t.Fatal("lost status", err, d.Events, d.Tasks)
	}
	changed := targets
	changed.ToDo.ID = "other"
	if e := q.Recover(ctx, client, changed); e != msgraph.ErrConflict || f.Events != 1 || f.Tasks != 1 || f.Deletes != 0 {
		t.Fatal("destination", e)
	}
	for range 2 {
		if e := q.Recover(ctx, client, targets); e != nil {
			t.Fatal(e)
		}
	}
	days, err = q.Days()
	d = days[draft.Key]
	if err != nil || d.Tasks == nil || d.Events.Writes[0].Outcome != msgraph.Confirmed || d.Tasks.Writes[0].Outcome != msgraph.Confirmed || d.Events.Deletes[0] != msgraph.Confirmed {
		t.Fatal("recovery", err, d.Events, d.Tasks)
	}
	tasks := f.Remaining()
	if f.Events != 1 || f.Tasks != 2 || f.Deletes != 1 || len(tasks) != 2 || tasks[0].Title != "new" || tasks[1] != original[1] {
		t.Fatal("duplicates", f.Events, f.Tasks, f.Deletes, len(tasks))
	}
}
