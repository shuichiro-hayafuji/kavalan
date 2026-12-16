// Package recovery はDBの復元点と、同じ時点の写真の整合性を判定する。
package recovery

import (
	"crypto/sha256"
	"errors"
	"io"
	"maps"
	"time"
)

type Digest [sha256.Size]byte

// Inventory は同一のDBスナップショットから取得する。Rowsは主キー順の全行の要約。
type Inventory struct {
	Count  int64
	Rows   Digest
	Photos map[string]Digest
}

type Point struct {
	Captured, Completed time.Time
	Dump                Digest
	Inventory           Inventory
}

var (
	ErrIncomplete = errors.New("バックアップが完了していません")
	ErrExpired    = errors.New("復元点が障害時点より24時間を超えて古くなっています")
	ErrDump       = errors.New("DBのバックアップが一致しません")
	ErrRecords    = errors.New("復元した記録が一致しません")
	ErrPhoto      = errors.New("写真が不足しているか内容が一致しません")
)

func (p Point) completeAt(at time.Time) bool {
	return !p.Captured.IsZero() && !p.Completed.Before(p.Captured) && !p.Completed.After(at) &&
		p.Dump != (Digest{}) && p.Inventory.Count >= 0 && p.Inventory.Rows != (Digest{}) && p.Inventory.Photos != nil
}

// CheckArchive は障害発生時点で使えたバックアップだけを、復元処理に渡す前に照合する。
func (p Point) CheckArchive(incident time.Time, dump io.Reader) error {
	if !p.completeAt(incident) {
		return ErrIncomplete
	}
	if incident.Sub(p.Captured) > 24*time.Hour {
		return ErrExpired
	}
	if !matches(dump, p.Dump) {
		return ErrDump
	}
	return nil
}

// CheckRestored はDB復元後、公開前に実行する。写真IDの一覧も取得時と一致する必要がある。
func (p Point) CheckRestored(got Inventory, open func(string) (io.ReadCloser, error)) error {
	want := p.Inventory
	if got.Count != want.Count || got.Rows != want.Rows || got.Photos == nil || !maps.Equal(got.Photos, want.Photos) {
		return ErrRecords
	}
	for id, hash := range want.Photos {
		if id == "" || open == nil {
			return ErrPhoto
		}
		f, err := open(id)
		if err != nil || f == nil {
			return ErrPhoto
		}
		ok := matches(f, hash)
		if f.Close() != nil || !ok {
			return ErrPhoto
		}
	}
	return nil
}

func matches(r io.Reader, want Digest) bool {
	if r == nil {
		return false
	}
	h := sha256.New()
	n, err := io.Copy(h, r)
	return err == nil && n > 0 && Digest(h.Sum(nil)) == want
}
