//go:build darwin || linux

package msgraph

import (
	"context"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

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

// Delegated は本人の接続で確認済みの委任スコープと保存先の両方で書き込みを制限する。
// スコープは接続側から受け取り、画面の入力やリクエストヘッダーからは受け取らない。
func (c Check) Delegated(scopes []string) Check {
	var out Check
	for _, scope := range scopes {
		switch scope {
		case "Calendars.ReadWrite":
			if c.Calendar.Kind == Event && c.Calendar.valid() {
				out.Calendar = c.Calendar
			}
		case "Tasks.ReadWrite":
			if c.ToDo.Kind == Task && c.ToDo.valid() {
				out.ToDo = c.ToDo
			}
		}
	}
	return out
}

// CurrentList は候補の照会前に、専用リストの所有者・共有状態とIDを再照合する。
func (c *Client) CurrentList(ctx context.Context, expected Destination) bool {
	if expected.Kind != Task || !expected.valid() {
		return false
	}
	current := c.resolve(ctx, Task)
	return current.valid() && current.ID == expected.ID
}
