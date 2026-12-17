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
