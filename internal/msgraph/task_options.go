//go:build darwin || linux

package msgraph

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

type taskRow struct {
	ID, Title, Status string
	Due               *clock `json:"dueDateTime"`
	Revision          string `json:"@odata.etag"`
}

// TaskOptions は確認済みの専用リストから未完了の予定化候補を読み直す。
// 途中までの結果で削除対象を決めない。
func (c *Client) TaskOptions(ctx context.Context, expected Destination) ([]dayplan.TaskOption, State) {
	if !c.CurrentList(ctx, expected) {
		return nil, Denied
	}
	out := []dayplan.TaskOption{}
	seen := map[string]bool{}
	invalid := false
	state := pages(ctx, c, expected.path(), "?$select=id,title,status,dueDateTime", func(row taskRow) {
		if invalid {
			return
		}
		if !validID(row.ID) || seen[row.ID] {
			invalid = true
			return
		}
		seen[row.ID] = true
		switch row.Status {
		case "completed":
			return
		case "notStarted", "inProgress", "waitingOnOthers", "deferred":
		default:
			invalid = true
			return
		}
		if !validRevision(row.Revision) || strings.TrimSpace(row.Title) == "" {
			invalid = true
			return
		}
		option := dayplan.TaskOption{ID: row.ID, Title: row.Title, Revision: row.Revision}
		if row.Due != nil {
			// 予定化ではTo Doの期限を現地の暦日として扱う。
			due, err := time.Parse(layout, strings.TrimSuffix(row.Due.DateTime, "Z"))
			if err != nil || due.Year() < 1 || strings.TrimSpace(row.Due.Zone) == "" {
				invalid = true
				return
			}
			option.Due = due.Format(time.DateOnly)
		}
		out = append(out, option)
	})
	if state != Ready {
		return nil, state
	}
	if invalid {
		return nil, Unavailable
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Title == out[j].Title {
			return out[i].ID < out[j].ID
		}
		return out[i].Title < out[j].Title
	})
	return out, Ready
}
