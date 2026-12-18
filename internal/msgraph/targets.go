//go:build darwin || linux

package msgraph

import (
	"context"
	"errors"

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

var errTargetRead = errors.New("保存先を確認できません")

func (j *journal) setTargetLogin(keys []string, needed bool, save func() error) error {
	changed := false
	for _, key := range keys {
		r := j.Batches[key]
		value := needed && r.pending()
		if r.TargetLogin != value {
			r.TargetLogin = value
			changed = true
		}
	}
	if changed {
		return save()
	}
	return nil
}

// currentTargets は確定時の保存先をすべて再取得してから処理を許可する。
// 再ログインが必要なら、登録結果を保ったまま履歴に理由を残す。
func (j *journal) currentTargets(ctx context.Context, c *Client, targets Check, keys []string, save func() error) (bool, error) {
	var calendar, list bool
	for _, key := range keys {
		b := j.Batches[key].Plan
		calendar = calendar || b.Kind == Event
		list = list || b.Kind == Task || len(b.Remove) != 0
	}
	for _, kind := range []Kind{Event, Task} {
		if kind == Event && !calendar || kind == Task && !list {
			continue
		}
		want := targets.Calendar
		if kind == Task {
			want = targets.ToDo
		}
		got := c.resolve(ctx, kind)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if got.Read == SignIn {
			return false, j.setTargetLogin(keys, true, save)
		}
		if got.Read == Unavailable || got.Eligibility == Unavailable {
			return false, errTargetRead
		}
		if !got.valid() || got.ID != want.ID {
			return false, ErrConflict
		}
	}
	if err := j.setTargetLogin(keys, false, save); err != nil {
		return false, err
	}
	return true, nil
}
