package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery/portable"
)

// 照合元はexport専用の保護された領域。読戻し側には書き込み権限を与えない。
func compareCopy(source *os.File, retrieved io.Reader) error {
	st, err := source.Stat()
	if err != nil || st.Size() <= 0 || retrieved == nil {
		return portable.ErrCopy
	}
	expected, actual := sha256.New(), sha256.New()
	n, err := io.Copy(expected, source)
	if err != nil || n != st.Size() {
		return portable.ErrCopy
	}
	got, err := io.Copy(actual, io.LimitReader(retrieved, n+1))
	if err != nil || got != n {
		return portable.ErrCopy
	}
	if !bytes.Equal(expected.Sum(nil), actual.Sum(nil)) {
		return portable.ErrCopy
	}
	return nil
}

// 提案だけを返し、オブジェクトや照合記録を削除しない。
func checkReadback(archive, witness, folder, key, candidate string, retrieved io.Reader, clock func() time.Time) (bool, error) {
	id, e := generationID(key)
	if e != nil || !privateFolder(folder) {
		return false, portable.ErrCopy
	}
	latestID, e := readProof(filepath.Join(witness, "latest"))
	if e != nil || latestID != id {
		return false, portable.ErrCopy
	}
	current, e := selectedPoint(archive, witness, key)
	if e != nil {
		return false, portable.ErrCopy
	}
	old, e := selectedPoint(archive, witness, candidate)
	if e != nil {
		return false, portable.ErrCopy
	}
	src, e := openPrivate(filepath.Join(folder, key+".age"))
	if e != nil {
		return false, portable.ErrCopy
	}
	defer src.Close()
	if compareCopy(src, retrieved) != nil {
		return false, portable.ErrCopy
	}
	end, e := readProof(filepath.Join(witness, "latest"))
	if e != nil || end != id {
		return false, portable.ErrCopy
	}
	return recovery.ExpiryCandidate(clock(), current, old)
}

func inspectCopy(key, candidate string) error {
	eligible, err := checkReadback(store, proof, "/copy", key, candidate, os.Stdin, time.Now)
	if err != nil {
		return err
	}
	_, err = fmt.Printf("読戻し一致 期限切れ候補=%t 削除なし\n", eligible)
	return err
}
