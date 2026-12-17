//go:build darwin || linux

package msgraph

import "github.com/shuichiro-hayafuji/kavalan/internal/dayplan"

func (c Check) available() dayplan.Targets {
	var t dayplan.Targets
	if c.Calendar.valid() && c.Calendar.Kind == Event {
		t.Calendar = c.Calendar.ID
	}
	if c.ToDo.valid() && c.ToDo.Kind == Task {
		t.ToDo = c.ToDo.ID
	}
	return t
}

func (b Batch) deliveryTarget() dayplan.DeliveryTarget {
	out := dayplan.DeliveryTarget{Kind: b.Kind, ID: b.TargetID}
	for _, r := range b.Remove {
		out.RemovalLists = append(out.RemovalLists, r.ListID)
	}
	return out
}

func (c Check) matchesDay(batches []Batch) bool {
	var targets []dayplan.DeliveryTarget
	for _, b := range batches {
		targets = append(targets, b.deliveryTarget())
	}
	return c.available().MatchesDay(targets)
}
