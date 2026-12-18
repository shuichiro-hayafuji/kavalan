package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

func proofPath(dir string, id recovery.Digest) string {
	return filepath.Join(dir, fmt.Sprintf("%x.proof", id))
}

func readProof(path string) (recovery.Digest, error) {
	var id recovery.Digest
	info, err := os.Lstat(path)
	if err != nil {
		return id, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != int64(len(id)) {
		return id, recovery.ErrManifest
	}
	f, err := os.Open(path)
	if err != nil {
		return id, err
	}
	defer f.Close()
	if current, e := f.Stat(); e != nil || !os.SameFile(info, current) {
		return id, recovery.ErrManifest
	}
	if _, err = io.ReadFull(f, id[:]); err != nil || id == (recovery.Digest{}) {
		return id, recovery.ErrManifest
	}
	return id, nil
}

// 世代ごとの控えは追記専用。最新の参照先とは別のファイルにする。
func writeProof(dir string, id recovery.Digest, latest bool) error {
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(id[:])
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return recovery.ErrManifest
	}
	if latest {
		if err = os.Rename(f.Name(), filepath.Join(dir, "latest")); err != nil {
			return err
		}
	} else {
		path := proofPath(dir, id)
		if err = os.Link(f.Name(), path); err != nil && !os.IsExist(err) {
			return err
		}
		if got, e := readProof(path); e != nil || got != id {
			return recovery.ErrManifest
		}
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// 新規取得では同時刻も拒否し、保存の再試行だけ同じ世代を許す。
func priorGeneration(archive, dir string, at time.Time, retry *recovery.Point) (recovery.Digest, error) {
	var zero recovery.Digest
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return zero, recovery.ErrManifest
	}
	old, err := readProof(filepath.Join(dir, "latest"))
	if err == nil {
		prior, err := recovery.LoadManifest(archive, old)
		if err != nil || at.Before(prior.Captured) || (at.Equal(prior.Captured) && (retry == nil || !retry.MatchesManifest(old))) {
			return zero, recovery.ErrManifest
		}
		return old, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return zero, err
	} else if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
		// 監視中に最新の参照先が消失した状態を初回扱いしない。
		return zero, recovery.ErrManifest
	}
	return zero, nil
}

// 単一の監視処理から呼ぶ。旧形式の最新分も、切り替え前に照合して控える。
func savePoint(archive, dir string, p recovery.Point) (recovery.Digest, error) {
	var zero recovery.Digest
	old, err := priorGeneration(archive, dir, p.Captured, &p)
	if err != nil {
		return zero, err
	}
	if old != zero {
		if err = writeProof(dir, old, false); err != nil {
			return zero, err
		}
	}
	id, err := p.SaveManifest(archive)
	if err != nil {
		return zero, err
	}
	if err = writeProof(dir, id, false); err != nil {
		return zero, err
	}
	return id, writeProof(dir, id, true)
}

// 明示した世代と別保管の控えの両方が一致した場合だけ復元する。
func selectedPoint(archive, dir, key string) (recovery.Point, error) {
	var id recovery.Digest
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || len(key) != hex.EncodedLen(len(id)) {
		return recovery.Point{}, recovery.ErrManifest
	}
	if _, err = hex.Decode(id[:], []byte(key)); err != nil || hex.EncodeToString(id[:]) != key {
		return recovery.Point{}, recovery.ErrManifest
	}
	got, err := readProof(proofPath(dir, id))
	if err != nil || got != id {
		return recovery.Point{}, recovery.ErrManifest
	}
	return recovery.LoadManifest(archive, id)
}
