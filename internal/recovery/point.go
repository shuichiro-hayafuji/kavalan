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
	if incident.Sub(p.Captured) > recoveryWindow {
		return ErrExpired
	}
	if !matches(dump, p.Dump) {
		return ErrDump
	}
	return nil
}

// OpenPhoto は現在の写真ではなく、取得時点の内容を指定して開く。
type OpenPhoto func(id string, hash Digest) (io.ReadCloser, error)

// Seal は保管先からダンプと各写真を読み戻せた場合に限り、復元点を確定する。
// dumpHash は転送前に計算した値。完了時刻は照合の後で記録する。
func Seal(captured time.Time, inv Inventory, dumpHash Digest, stored io.Reader, open OpenPhoto, clock func() time.Time) (Point, error) {
	inv.Photos = maps.Clone(inv.Photos)
	p := Point{Captured: captured, Inventory: inv, Dump: dumpHash}
	if clock == nil || captured.IsZero() || inv.Count < 0 || inv.Rows == (Digest{}) || inv.Photos == nil {
		return Point{}, ErrIncomplete
	}
	if !matches(stored, dumpHash) {
		return Point{}, ErrDump
	}
	if err := inv.CheckPhotos(open); err != nil {
		return Point{}, err
	}
	p.Completed = clock()
	if !p.completeAt(p.Completed) {
		return Point{}, ErrIncomplete
	}
	return p, nil
}

// CheckRestored はDB復元後、公開前に実行する。写真IDの一覧も取得時と一致する必要がある。
func (p Point) CheckRestored(got Inventory, open OpenPhoto) error {
	if !p.completeAt(p.Completed) {
		return ErrIncomplete
	}
	want := p.Inventory
	if got.Count != want.Count || got.Rows != want.Rows || got.Photos == nil || !maps.Equal(got.Photos, want.Photos) {
		return ErrRecords
	}
	return want.CheckPhotos(open)
}

// CheckPhotos は一覧にある写真を読み直し、内容を照合する。
func (inv Inventory) CheckPhotos(open OpenPhoto) error {
	for id, hash := range inv.Photos {
		if id == "" || open == nil {
			return ErrPhoto
		}
		f, err := open(id, hash)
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
