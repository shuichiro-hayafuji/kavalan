//go:build darwin || linux

package msgraph

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

var (
	ErrJournal  = errors.New("操作記録を安全に読み書きできません")
	ErrConflict = errors.New("確定内容または操作IDが一致しません")
)

const maxJournal = 16 << 20

type Queue struct {
	store QueueStore
	dir   string
	now   func() time.Time
	demo  *memoryJournal
}

type journal struct {
	Choices     dayplan.Choices
	Version     int
	Batches     map[string]*record
	Days        map[string]confirmedDay
	Preferences dayplan.Preferences
}

type record struct {
	Plan        Batch
	Writes      []progress
	Deletes     []State
	TargetLogin bool `json:",omitempty"`
}

type progress = dayplan.Progress

// 初回だけ専用ディレクトリを作る。既存の記録が消えた場合は自動初期化しない。
func InitQueue(dir string) (*Queue, error) {
	if !filepath.IsAbs(dir) || os.Mkdir(dir, 0700) != nil {
		return nil, ErrJournal
	}
	q := &Queue{dir: dir, now: time.Now}
	return q, q.locked(true, func(j *journal, save func() error) error { return save() })
}
func OpenQueue(dir string) (*Queue, error) {
	q := &Queue{dir: dir, now: time.Now}
	return q, q.locked(false, func(*journal, func() error) error { return nil })
}

func (q *Queue) locked(init bool, fn func(*journal, func() error) error) error {
	if q.store != nil {
		return q.storedAt("", fn)
	}
	if q.demo != nil {
		return q.demo.locked(fn)
	}
	info, err := os.Lstat(q.dir)
	if !filepath.IsAbs(q.dir) || err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return ErrJournal
	}
	d, err := os.Open(q.dir)
	if err != nil {
		return ErrJournal
	}
	defer d.Close()
	if syscall.Flock(int(d.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return ErrJournal
	}
	defer syscall.Flock(int(d.Fd()), syscall.LOCK_UN)
	path := filepath.Join(q.dir, "journal")
	j := journal{Version: 1, Batches: map[string]*record{}}
	if !init {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > maxJournal {
			return ErrJournal
		}
		f, err := os.Open(path)
		if err != nil {
			return ErrJournal
		}
		b, err := io.ReadAll(io.LimitReader(f, maxJournal+1))
		f.Close()
		if err != nil || len(b) <= sha256.Size || len(b) > maxJournal {
			return ErrJournal
		}
		data := b[sha256.Size:]
		sum := sha256.Sum256(data)
		if !bytes.Equal(sum[:], b[:sha256.Size]) || json.Unmarshal(data, &j) != nil || j.Version != 1 || j.Batches == nil {
			return ErrJournal
		}
	}
	return fn(&j, func() error {
		b, err := json.Marshal(j)
		if err != nil || len(b)+sha256.Size > maxJournal {
			return ErrJournal
		}
		sum := sha256.Sum256(b)
		f, err := os.CreateTemp(q.dir, ".pending-")
		if err != nil {
			return ErrJournal
		}
		defer os.Remove(f.Name())
		_, err = f.Write(append(sum[:], b...))
		if err == nil {
			err = f.Sync()
		}
		if f.Close() != nil || err != nil || os.Rename(f.Name(), path) != nil || d.Sync() != nil {
			return ErrJournal
		}
		return nil
	})
}
