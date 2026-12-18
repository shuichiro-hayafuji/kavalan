//go:build darwin || linux

package msgraph

import "testing"

// 286a177 の ResumeDay が確定済みの操作に適用していた検査。
func originalTargetCheck(c Check, batches []Batch) bool {
	if len(batches) < 1 || len(batches) > 2 {
		return false
	}
	for i, b := range batches {
		dest, kind := c.Calendar, Event
		if i == 1 {
			dest, kind = c.ToDo, Task
		}
		if !dest.valid() || dest.Kind != kind || b.Kind != kind || dest.ID != b.TargetID {
			return false
		}
		for _, r := range b.Remove {
			if !c.ToDo.valid() || c.ToDo.Kind != Task || c.ToDo.ID != r.ListID {
				return false
			}
		}
	}
	return true
}

func TestDayTargetParity(t *testing.T) {
	variants := func(k Kind) []Destination {
		d := target(k)
		return []Destination{d, {}, {k, "other", Ready, Ready}, {k, d.ID, Denied, Ready}, {k, d.ID, Ready, Unavailable}, {"other", d.ID, Ready, Ready}}
	}
	event := Batch{Kind: Event, TargetID: target(Event).ID}
	task := Batch{Kind: Task, TargetID: target(Task).ID}
	remove := event
	remove.Remove = []Removal{{ListID: task.TargetID}}
	changed := event
	changed.Remove = []Removal{{ListID: task.TargetID}, {ListID: "other"}}
	for _, cal := range variants(Event) {
		for _, list := range variants(Task) {
			c := Check{Calendar: cal, ToDo: list}
			for i, bs := range [][]Batch{nil, {event}, {task}, {event, task}, {task, event}, {event, event}, {event, task, task}, {remove}, {remove, task}, {changed}, {changed, task}, {{Kind: "other", TargetID: event.TargetID}}} {
				if c.matchesDay(bs) != originalTargetCheck(c, bs) {
					t.Fatal(i, c)
				}
			}
		}
	}
}

func TestRecoveryChecksAllTargetsBeforeWrite(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	p, b, e := d.prepare()
	if e != nil || q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest) != nil {
		t.Fatal("confirmation", e)
	}
	c, _ := mock(t)
	ctx := t.Context()
	for _, batch := range b {
		if _, e := q.Resume(ctx, c, batch.Key); e != ErrConflict {
			t.Fatal("partial", e)
		}
	}
	check := Check{Calendar: d.Calendar, ToDo: d.List}
	for _, modify := range []func(*Check){
		func(c *Check) { c.ToDo.ID = "other" },
		func(c *Check) { c.Calendar.ID = "other" },
		func(c *Check) { c.ToDo.Eligibility = Denied },
		func(c *Check) { c.Calendar.Read = Denied },
	} {
		changed := check
		modify(&changed)
		if e := q.Recover(ctx, c, changed); e != ErrConflict {
			t.Fatal("destination", e)
		}
	}
	if e := q.locked(false, func(j *journal, save func() error) error {
		j.Batches[b[1].Key].Plan.Entries[0].Title = "changed"
		return save()
	}); e != nil {
		t.Fatal(e)
	}
	if e := q.Recover(ctx, c, check); e != ErrConflict && e != ErrJournal {
		t.Fatal("changed content", e)
	}
}

func TestRecoverStandaloneTask(t *testing.T) {
	q, b := fixture(t, Task)
	if err := q.Confirm(b); err != nil {
		t.Fatal(err)
	}
	c, _ := mock(t)
	if e := q.Recover(t.Context(), c, Check{Calendar: target(Event)}); e != ErrConflict {
		t.Fatal(e)
	}
	data := result(b.Entries[0], Task)
	path := target(Task).path()
	client, posts := mock(t, listOK, listOK, step{"POST", path, 201, data}, step{"GET", path + "/external", 200, data})
	if err := q.Recover(t.Context(), client, Check{ToDo: target(Task)}); err != nil {
		t.Fatal(err)
	}
	if err := q.Recover(t.Context(), client, Check{}); err != nil || len(*posts) != 1 {
		t.Fatal(err)
	}
}

func TestDayLiveTargetsBeforeAnyWrite(t *testing.T) {
	for _, all := range []bool{false, true} {
		q, _ := fixture(t, Event)
		d := draft()
		p, err := d.Preview()
		if err != nil || q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest) != nil {
			t.Fatal("confirmation", err)
		}
		targets := Check{Calendar: d.Calendar, ToDo: d.List}
		for _, steps := range [][]step{
			{{"GET", calendars, 200, `{"id":"other","canEdit":true}`}},
			{calendarOK, {"GET", lists, 200, `{"value":[]}`}},
			{calendarOK, {"GET", lists, 200, `{"value":[{"id":"other","displayName":"KAVALAN","isOwner":true,"isShared":false}]}`}},
		} {
			client, _ := mock(t, steps...)
			if all {
				err = q.Recover(t.Context(), client, targets)
			} else {
				err = q.ResumeDay(t.Context(), client, targets, d.Key, p.Digest)
			}
			if err != ErrConflict {
				t.Fatal("保存先変更", err)
			}
			days, err := q.Days()
			s := days[d.Key]
			if err != nil || s.Events.Writes[0].Outcome != Unchecked || s.Tasks.Writes[0].Outcome != Unchecked || s.Events.Deletes[0] != Unchecked {
				t.Fatal("保存先の照合前に処理を進めました", err)
			}
		}
	}
}

func TestDayPreflightInterrupted(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	p, err := d.Preview()
	if err != nil || q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest) != nil {
		t.Fatal("confirmation", err)
	}
	targets := Check{Calendar: d.Calendar, ToDo: d.List}
	for _, tc := range []struct {
		status int
		want   error
	}{
		{503, errTargetRead}, {403, ErrConflict}, {401, nil},
	} {
		client, _ := mock(t, calendarOK, step{"GET", lists, tc.status, ""})
		if err := q.ResumeDay(t.Context(), client, targets, d.Key, p.Digest); err != tc.want {
			t.Fatal(tc.status, err)
		}
		days, err := q.Days()
		s := days[d.Key]
		if err != nil || s.Events.Writes[0].Outcome != Unchecked || s.Tasks.Writes[0].Outcome != Unchecked || s.Events.Deletes[0] != Unchecked || s.Events.Writes[0].Detail != Unchecked || s.Tasks.Writes[0].Detail != Unchecked || s.Events.NeedsLogin != (tc.status == 401) || s.Tasks.NeedsLogin != (tc.status == 401) {
			t.Fatal(tc.status, err, s.Events, s.Tasks)
		}
	}
}
