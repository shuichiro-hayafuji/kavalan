//go:build darwin || linux

package msgraph

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

const activeSource = `{"id":"source","title":"fixture","status":"notStarted","@odata.etag":"v1"}`

func sourceClient(t *testing.T) *Client {
	t.Helper()
	c, _ := mock(t, listOK, step{"GET", target(Task).path(), 200, `{"value":[` + activeSource + `]}`})
	return c
}

func draft() DayDraft {
	edits := []dayplan.Placement{{ID: "change", Slot: dayplan.Slot{Start: 480, End: 540}}}
	return DayDraft{
		Key: "day-confirmation-01",
		Day: dayplan.Day{Date: "2032-02-29", Free: []dayplan.Slot{{Start: 480, End: 540}}, Activities: []dayplan.Activity{
			{ID: "read", Title: "読書", Priority: dayplan.Medium, Minutes: 30, Due: "2032-03-01"},
			{ID: "walk", Title: "fixture", Priority: dayplan.Low, Minutes: 30},
			{ID: "change", Title: "運動", Priority: dayplan.Low, Optional: true, Minutes: 60},
		}},
		Calendar: target(Event), List: target(Task),
		Selected: []string{"change"}, Edits: &edits, Keep: map[string]bool{"read": true},
		Sources: map[string][]dayplan.Source{"walk": {{ListID: target(Task).ID, TaskID: "source", Title: "fixture", Revision: "v1"}}},
	}
}

func TestDayReplay(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	p, b, err := d.prepare()
	if err != nil || len(b) != 2 || len(p.Review.Events) != 1 || len(p.Review.Delete) != 1 || len(p.Review.Create) != 1 {
		t.Fatal(err)
	}
	if !b[0].Entries[0].Start.Equal(sample(Event).Start) || b[1].Entries[0].Due != "2032-03-01" {
		t.Fatal("date")
	}
	if days, e := q.Days(); e != nil || len(days) != 0 {
		t.Fatal("draft persisted")
	}
	if err = q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest); err != nil {
		t.Fatal(err)
	}
	q, err = OpenQueue(q.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.ConfirmDay(t.Context(), nil, d, p.Digest); err != nil {
		t.Fatal(err)
	}
	days, err := q.Days()
	if err != nil || len(days) != 1 || days[d.Key].Preview.Digest != p.Digest || days[d.Key].Tasks == nil {
		t.Fatal(err)
	}
	if counts, err := q.ScheduleSummary(d.Day.Date); err != nil || counts != (dayplan.ScheduleSummary{Plans: 1, Placed: 1, Unplaced: 2}) {
		t.Fatal(counts, err)
	}
	if counts, err := q.ScheduleSummary("2032-03-01"); err != nil || counts != (dayplan.ScheduleSummary{}) {
		t.Fatal(counts, err)
	}
	ctx := context.Background()
	if err = q.Recover(ctx, New(""), Check{Calendar: d.Calendar, ToDo: d.List}); err != nil {
		t.Fatal(err)
	}
	days, err = q.Days()
	if err != nil || !days[d.Key].Events.NeedsLogin || !days[d.Key].Tasks.NeedsLogin {
		t.Fatal("sign in")
	}
	if counts, err := q.PendingSummary(d.List); err != nil || counts != (PendingSummary{Plans: 1}) {
		t.Fatal("一度の確定を重複計上", counts, err)
	}
	steps := []step{calendarOK, listOK}
	if b[0].Key > b[1].Key {
		b[0], b[1] = b[1], b[0]
	}
	for _, batch := range b {
		k := batch.Kind
		data := result(batch.Entries[0], k)
		check := calendarOK
		if k == Task {
			check = listOK
		}
		path := target(k).path()
		steps = append(steps, check, step{"POST", path, 201, data}, step{"GET", path + "/external", 200, data})
		if k == Event {
			steps = append(steps, listOK, original, step{"DELETE", sourcePath, 204, ""})
		}
	}
	c, posts := mock(t, steps...)
	for i := 0; i < 2; i++ {
		if err = q.Recover(ctx, c, Check{Calendar: d.Calendar, ToDo: d.List}); err != nil {
			t.Fatal(err)
		}
	}
	if len(*posts) != 2 {
		t.Fatal("duplicate")
	}
	days, err = q.Days()
	if counts, err := q.PendingSummary(d.List); err != nil || counts != (PendingSummary{}) {
		t.Fatal("確認済みの件数", counts, err)
	}
	s := days[d.Key]
	if err != nil || s.Events.Deletes[0] != Confirmed || s.Tasks.NeedsLogin || s.Events.NeedsLogin || s.Tasks.Writes[0].Outcome != Confirmed || s.Events.Writes[0].Outcome != Confirmed {
		t.Fatal("incomplete")
	}
	if q.SetMissed(d.Key, "walk", true) != ErrConflict {
		t.Fatal("deferred")
	}
	for _, missed := range []bool{true, true, false} {
		if q.SetMissed(d.Key, "change", missed) != nil || q.ConfirmDay(t.Context(), nil, d, p.Digest) != nil {
			t.Fatal("missed")
		}
		h, e := q.History()
		if e != nil || h["walk"].Deferred != 1 || h["read"].Deferred != 1 || (h["change"].Missed == 1) != missed {
			t.Fatal(h)
		}
	}
}
func TestDayConfirmationMismatch(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	p, err := d.Preview()
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*DayDraft){
		func(v *DayDraft) { v.Calendar.ID = "other" },
		func(v *DayDraft) { v.Sources["walk"][0].Revision = "v2" },
		func(v *DayDraft) { v.Keep["read"] = false },
		func(v *DayDraft) { v.List.ID = "other" },
		func(v *DayDraft) { v.Calendar.Eligibility = Denied },
		func(v *DayDraft) { v.Edits = nil },
	} {
		v := draft()
		mutate(&v)
		if q.ConfirmDay(t.Context(), nil, v, p.Digest) == nil {
			t.Fatal("stale")
		}
	}
	if r, e := q.Reports(); e != nil || len(r) != 0 {
		t.Fatal("unexpected registration")
	}
	if q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest) != nil {
		t.Fatal("confirm")
	}
	d.Calendar.ID = "other"
	updated, _ := d.Preview()
	if q.ConfirmDay(t.Context(), nil, d, updated.Digest) != ErrConflict {
		t.Fatal("key collision")
	}
}
func TestAtomicDay(t *testing.T) {
	q, _ := fixture(t, Task)
	d := draft()
	p, b, err := d.prepare()
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Confirm(b[1]); err != nil {
		t.Fatal(err)
	}
	if q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest) != ErrConflict {
		t.Fatal("conflict")
	}
	reports, e := q.Reports()
	if e != nil || len(reports) != 1 || len(reports[b[0].Key].Writes) != 0 {
		t.Fatal("partial")
	}
	if h, e := q.History(); e != nil || len(h) != 0 {
		t.Fatal(h)
	}
}
func TestTechnicalSkipDoesNotCount(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	d.Keep["read"] = false
	p, e := d.Preview()
	if e != nil || q.ConfirmDay(t.Context(), sourceClient(t), d, p.Digest) != nil {
		t.Fatal(e)
	}
	q.now = func() time.Time { return sample(Event).End }
	c, _ := mock(t, calendarOK, listOK, listOK, original, step{"DELETE", sourcePath, 204, ""})
	if err := q.Recover(context.Background(), c, Check{Calendar: d.Calendar, ToDo: d.List}); err != nil {
		t.Fatal(err)
	}
	h, e := q.History()
	if e != nil || h["change"] != (dayplan.Count{}) || len(h) != 2 {
		t.Fatal(h)
	}
}

func TestPreferencePersistence(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	d.Edits = nil
	d.Keep = nil
	d.Selected = nil
	before, e := d.Preview()
	if e != nil {
		t.Fatal(e)
	}
	change := dayplan.Preferences{Rules: []dayplan.Preference{{Title: "fixture", Start: d.Day.Date, End: d.Day.Date, Mode: dayplan.Pause}}}
	saved, e := q.SavePreferences(change)
	if e != nil || saved.Revision != 1 {
		t.Fatal(e)
	}
	if _, e = q.SavePreferences(change); e != ErrConflict {
		t.Fatal("stale edit")
	}
	if q.ConfirmDay(t.Context(), nil, d, before.Digest) != ErrConflict {
		t.Fatal("old draft accepted")
	}
	q, e = OpenQueue(q.dir)
	if e != nil {
		t.Fatal(e)
	}
	d.Preferences, e = q.Preferences()
	if e != nil || len(d.Preferences.Rules) != 1 {
		t.Fatal(e)
	}
	after, e := d.Preview()
	if e != nil || len(after.Applied) != 1 || len(after.Review.Events) != 1 || len(after.Review.Delete) != 0 || len(after.Review.History.Deferred) != 0 {
		t.Fatal(after, e)
	}
	if q.ConfirmDay(t.Context(), nil, d, after.Digest) != nil {
		t.Fatal("confirm")
	}
	saved.Rules = nil
	if _, e = q.SavePreferences(saved); e != nil {
		t.Fatal(e)
	}
	if q.ConfirmDay(t.Context(), nil, d, after.Digest) != nil {
		t.Fatal("replay")
	}
	days, e := q.Days()
	if e != nil || len(days[d.Key].Preview.Applied) != 1 {
		t.Fatal("history")
	}
}

func TestResumeDayScope(t *testing.T) {
	q, c, targets := NewDemo()
	d := draft()
	d.Calendar, d.List = targets.Calendar, targets.ToDo
	d.Sources = nil
	p, err := d.Preview()
	if err != nil || q.ConfirmDay(t.Context(), nil, d, p.Digest) != nil {
		t.Fatal(err)
	}
	other := d
	other.Key = "day-confirmation-02"
	p2, err := other.Preview()
	if err != nil || q.ConfirmDay(t.Context(), nil, other, p2.Digest) != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Check){
		func(v *Check) { v.Calendar.ID = "changed" },
		func(v *Check) { v.Calendar.Eligibility = Denied },
		func(v *Check) { v.ToDo.Read = Denied },
	} {
		bad := targets
		change(&bad)
		if err := q.ResumeDay(t.Context(), c, bad, d.Key, p.Digest); err != ErrConflict {
			t.Fatal("authority", err)
		}
	}
	if q.ResumeDay(t.Context(), c, targets, d.Key, p2.Digest) != ErrConflict {
		t.Fatal("wrong confirmation")
	}
	for i := 0; i < 2; i++ {
		if err := q.ResumeDay(t.Context(), c, targets, d.Key, p.Digest); err != nil {
			t.Fatal(err)
		}
	}
	days, err := q.Days()
	if err != nil || days[d.Key].Events.Writes[0].Outcome != Confirmed || days[other.Key].Events.Writes[0].Outcome != Unchecked || len(c.DemoTasks()) != 1 {
		t.Fatal("unrelated replay", err, days[d.Key].Events, days[other.Key].Events)
	}
}

func TestSourceChangedBeforeConfirmation(t *testing.T) {
	for _, mode := range []string{"schedule", "delete"} {
		t.Run(mode, func(t *testing.T) {
			d := draft()
			if mode == "schedule" {
				d.Edits = nil
				d.Selected = nil
				d.Keep = nil
			}
			p, err := d.Preview()
			if err != nil || (len(p.Review.Delete) > 0) != (mode == "delete") {
				t.Fatal("preview", err)
			}
			for name, row := range map[string]string{
				"completed": strings.Replace(activeSource, "notStarted", "completed", 1),
				"edited":    strings.Replace(activeSource, "fixture", "other", 1),
				"revision":  strings.Replace(activeSource, "v1", "v2", 1),
				"deadline":  strings.Replace(activeSource, `"id"`, `"dueDateTime":{"dateTime":"2032-03-01T00:00:00","timeZone":"UTC"},"id"`, 1),
				"missing":   "",
				"offline":   "",
			} {
				t.Run(name, func(t *testing.T) {
					q, _ := fixture(t, Event)
					page := step{"GET", d.List.path(), 200, `{"value":[` + row + `]}`}
					want := ErrConflict
					if name == "offline" {
						page.code = 503
						want = ErrSourceRead
					}
					c, _ := mock(t, listOK, page)
					if err := q.ConfirmDay(t.Context(), c, d, p.Digest); err != want {
						t.Fatal(err)
					}
					if days, err := q.Days(); err != nil || len(days) != 0 {
						t.Fatal("day saved", err)
					}
					if reports, err := q.Reports(); err != nil || len(reports) != 0 {
						t.Fatal("write queued", err)
					}
				})
			}
		})
	}
}

func TestCheckDayOnlyReadsUnknown(t *testing.T) {
	q, _ := fixture(t, Event)
	d := draft()
	p, batches, err := d.prepare()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := q.ConfirmDay(ctx, sourceClient(t), d, p.Digest); err != nil {
		t.Fatal(err)
	}
	targets := Check{Calendar: d.Calendar, ToDo: d.List}
	check := func(want error, steps ...step) {
		t.Helper()
		c, _ := mock(t, steps...)
		if err := q.CheckDay(ctx, c, targets, d.Key, p.Digest); err != want {
			t.Fatal(err)
		}
	}
	check(nil)
	client, _ := mock(t, calendarOK, listOK, calendarOK, step{"POST", d.Calendar.path(), 0, ""}, listOK, step{"POST", d.List.path(), 0, ""})
	if err := q.ResumeDay(ctx, client, targets, d.Key, p.Digest); err != nil {
		t.Fatal(err)
	}
	q, err = OpenQueue(q.dir)
	if err != nil {
		t.Fatal(err)
	}
	check(ErrConflict, step{"GET", calendars, 200, strings.Replace(cal, "calendar-private", "other", 1)})
	check(ErrConflict, calendarOK, step{"GET", lists, 200, strings.Replace(listPage, "list-private", "other", 1)})
	steps := []step{calendarOK, listOK}
	for _, b := range batches {
		path := target(b.Kind).path()
		data := result(b.Entries[0], b.Kind)
		steps = append(steps, step{"GET", path, 200, `{"value":[` + data + `]}`}, step{"GET", path + "/external", 200, data})
	}
	check(nil, steps...)
	check(nil)
	days, err := q.Days()
	status := days[d.Key]
	if err != nil || status.Events.Writes[0].Outcome != Confirmed || status.Tasks.Writes[0].Outcome != Confirmed || status.Events.Deletes[0] != Unchecked {
		t.Fatal("照合で削除を進めたか、結果を保存できませんでした", err)
	}
}
