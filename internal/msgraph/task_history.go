//go:build darwin || linux

package msgraph

import (
	"context"
	"sort"
)

// TaskReceipt は単独で依頼した時点の内容。外部IDや現在の完了状態は含めない。
type TaskReceipt struct {
	Key, Title, Due string
	Outcome         State
}

func (j *journal) standaloneTasks(list Destination) map[string]*record {
	records := map[string]*record{}
	for key, r := range j.Batches {
		if r == nil || r.Plan.Kind != Task || r.Plan.TargetID != list.ID || r.Plan.Key != key || len(r.Writes) != 1 || len(r.Plan.Entries) != 1 || r.Plan.Entries[0].OperationID != key || !r.Plan.valid() {
			continue
		}
		records[key] = r
	}
	for _, day := range j.Days {
		for _, key := range day.Keys {
			delete(records, key)
		}
	}
	return records
}

// TaskHistory は保存済みの依頼だけを返す。履歴の表示で外部通信を開始しない。
func (q *Queue) TaskHistory(list Destination) ([]TaskReceipt, error) {
	if list.Kind != Task || !list.valid() {
		return nil, ErrConflict
	}
	out := []TaskReceipt{}
	err := q.locked(false, func(j *journal, _ func() error) error {
		for key, r := range j.standaloneTasks(list) {
			e := r.Plan.Entries[0]
			out = append(out, TaskReceipt{key, e.Title, e.Due, r.Writes[0].Outcome})
		}
		return nil
	})
	sort.Slice(out, func(i, k int) bool {
		a, b := out[i], out[k]
		if (a.Outcome == Confirmed) != (b.Outcome == Confirmed) {
			return b.Outcome == Confirmed
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.Key < b.Key
	})
	return out, err
}

// CheckTask は結果不明の依頼を照合する。未送信や失敗した依頼の新規送信は行わない。
func (q *Queue) CheckTask(ctx context.Context, c *Client, list Destination, key string) error {
	if c == nil || list.Kind != Task || !list.valid() {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		r := j.standaloneTasks(list)[key]
		if r == nil {
			return ErrConflict
		}
		if r.Writes[0].Outcome == Confirmed {
			return nil
		}
		if r.Writes[0].Outcome != Unknown || !c.CurrentList(ctx, list) {
			return ErrConflict
		}
		return q.resumeRecord(ctx, c, r, save)
	})
}

// RetryTask は本人が表示中の単独タスクと保存済みの依頼が一致するときだけ再開する。
// 新しい依頼は作らず、別の端末で登録済みならその結果を維持する。
func (q *Queue) RetryTask(ctx context.Context, c *Client, list Destination, shown TaskReceipt) error {
	if c == nil || list.Kind != Task || !list.valid() || (shown.Outcome != Failed && shown.Outcome != Unchecked) {
		return ErrConflict
	}
	return q.locked(false, func(j *journal, save func() error) error {
		r := j.standaloneTasks(list)[shown.Key]
		if r == nil || r.Plan.Entries[0].Title != shown.Title || r.Plan.Entries[0].Due != shown.Due {
			return ErrConflict
		}
		if r.Writes[0].Outcome == Confirmed {
			return nil
		}
		if r.Writes[0].Outcome != shown.Outcome || !c.CurrentList(ctx, list) {
			return ErrConflict
		}
		return q.resumeRecord(ctx, c, r, save)
	})
}
