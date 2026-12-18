//go:build darwin || linux

package msgraph

import (
	"context"
	"slices"
)

// Inspection は保存先の読み取りと委任された権限だけを扱う。
// テスト登録や読み戻しの結果は個別の操作記録で確認する。
type Inspection struct {
	Read, Target, Permission State
}

func (c *Client) InspectDestinations(ctx context.Context, expected Check, scopes []string) (Inspection, Inspection) {
	inspect := func(kind Kind, prefix string, dest Destination) Inspection {
		result := Inspection{Unchecked, Unchecked, Unchecked}
		if c == nil {
			return result
		}
		writable := slices.Contains(scopes, prefix+".ReadWrite")
		result.Permission = Denied
		if writable {
			result.Permission = Ready
		}
		basic := kind == Event && slices.Contains(scopes, "Calendars.ReadBasic")
		if !writable && !basic && !slices.Contains(scopes, prefix+".Read") {
			result.Read = Denied
			return result
		}
		current := c.resolve(ctx, kind)
		result.Read = current.Read
		result.Target = current.Eligibility
		if current.valid() {
			switch {
			case dest.Kind != kind || !validID(dest.ID):
				result.Target = Unchecked
			case dest.ID != current.ID:
				result.Target = Mismatch
			case !dest.valid():
				result.Target = Denied
			}
		}
		return result
	}
	return inspect(Event, "Calendars", expected.Calendar), inspect(Task, "Tasks", expected.ToDo)
}
