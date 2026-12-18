//go:build darwin || linux

package msgraph

import (
	"bytes"
	"context"
	"encoding/json"
	"time"
)

// QueueStore は所有者一人分の外部操作を版付きで保存する。
type QueueStore interface {
	ReadQueue(context.Context) (int64, []byte, error)
	WriteQueue(context.Context, int64, []byte) (bool, error)
}

func OpenStoredQueue(store QueueStore) (*Queue, error) {
	if store == nil {
		return nil, ErrJournal
	}
	q := &Queue{store: store, now: time.Now}
	return q, q.locked(false, func(*journal, func() error) error { return nil })
}

func (q *Queue) storedAt(version string, fn func(*journal, func() error) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	revision, raw, err := q.store.ReadQueue(ctx)
	cancel()
	if err != nil {
		return ErrJournal
	}
	j := journal{Version: 1, Batches: map[string]*record{}}
	if revision < 0 || revision == 0 && len(raw) != 0 {
		return ErrJournal
	}
	if revision != 0 {
		if err := decodeJournal(raw, &j); err != nil {
			return err
		}
	}
	return fn(&j, func() error {
		data, err := json.Marshal(j)
		if err != nil || len(data) > maxJournal {
			return ErrJournal
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var ok bool
		if version == "" {
			ok, err = q.store.WriteQueue(ctx, revision, data)
		} else {
			guarded, supported := q.store.(interface {
				WriteQueueAtBook(context.Context, int64, []byte, string) (bool, error)
			})
			if !supported {
				return ErrJournal
			}
			ok, err = guarded.WriteQueueAtBook(ctx, revision, data, version)
		}
		if err != nil {
			return ErrJournal
		}
		if !ok {
			return ErrConflict
		}
		revision++
		return nil
	})
}

// ExportJournal は移行時に予定、方針、操作の経過をまとめて読み出す。外部送信は行わない。
func (q *Queue) ExportJournal() ([]byte, error) {
	var data []byte
	err := q.locked(false, func(j *journal, _ func() error) error {
		var e error
		data, e = json.Marshal(j)
		return e
	})
	return data, err
}

func decodeJournal(raw []byte, j *journal) error {
	// PostgreSQLのjsonbは区切りの後に空白を加える。保存時と同じく
	// 文字列の中の空白は残し、区切りの空白を除いた長さで判定する。
	if len(raw) > maxJournal {
		if len(raw) > 2*maxJournal {
			return ErrJournal
		}
		var compact bytes.Buffer
		if json.Compact(&compact, raw) != nil || compact.Len() > maxJournal {
			return ErrJournal
		}
		raw = compact.Bytes()
	}
	if json.Unmarshal(raw, j) != nil || j.Version != 1 || j.Batches == nil {
		return ErrJournal
	}
	for key, r := range j.Batches {
		if r == nil || r.Plan.Key != key || !r.Plan.valid() || len(r.Writes) != len(r.Plan.Entries) || len(r.Deletes) != len(r.Plan.Remove) {
			return ErrJournal
		}
		for _, p := range r.Writes {
			switch p.Outcome {
			case Unchecked, Unknown, Confirmed, Skipped, Failed:
			default:
				return ErrJournal
			}
		}
	}
	return nil
}

// PrepareRestoredQueue は復元先でのみ使う。変更が不要ならnilを返す。
// 新しい形式の記録を古いプログラムで書き戻して情報を失わないようにする。
func PrepareRestoredQueue(raw []byte) ([]byte, error) {
	var j journal
	if err := decodeJournal(raw, &j); err != nil {
		return nil, err
	}
	changed := false
	for _, r := range j.Batches {
		for i, p := range r.Writes {
			if next := p.AfterRestore(); next != p {
				r.Writes[i] = next
				changed = true
			}
		}
	}
	if !changed {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(new(journal)) != nil {
		return nil, ErrJournal
	}
	data, err := json.Marshal(j)
	if err != nil || len(data) > maxJournal {
		return nil, ErrJournal
	}
	return data, nil
}
