package main

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery/portable"
)

func openPrivate(path string) (*os.File, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, portable.ErrCopy
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, portable.ErrCopy
	}
	if now, e := f.Stat(); e != nil || !os.SameFile(info, now) {
		f.Close()
		return nil, portable.ErrCopy
	}
	return f, nil
}

func privateFolder(path string) bool {
	info, e := os.Lstat(path)
	return e == nil && info.IsDir() && info.Mode().Perm()&0077 == 0
}

func keyLine(path string) string {
	f, e := openPrivate(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 256))
	if e != nil || len(data) == 256 {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func generationID(key string) (recovery.Digest, error) {
	var id recovery.Digest
	if len(key) != 64 {
		return id, portable.ErrCopy
	}
	if _, e := hex.Decode(id[:], []byte(key)); e != nil || hex.EncodeToString(id[:]) != key || id == (recovery.Digest{}) {
		return recovery.Digest{}, portable.ErrCopy
	}
	return id, nil
}

func exportCopy(archive, witness, output, keyPath, key string) error {
	id, e := generationID(key)
	if e != nil || !privateFolder(output) {
		return portable.ErrCopy
	}
	p, e := selectedPoint(archive, witness, key)
	if e != nil {
		return portable.ErrCopy
	}
	recipient, e := age.ParseX25519Recipient(keyLine(keyPath))
	if e != nil {
		return portable.ErrCopy
	}
	dump, e := openPrivate(filepath.Join(archive, fmt.Sprintf("%x.dump", p.Dump)))
	if e != nil {
		return portable.ErrCopy
	}
	defer dump.Close()
	f, e := os.CreateTemp(output, ".pending-*")
	if e != nil {
		return portable.ErrCopy
	}
	defer os.Remove(f.Name())
	e = portable.Encrypt(f, recipient, id, p, dump)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return portable.ErrCopy
	}
	if os.Link(f.Name(), filepath.Join(output, key+".age")) != nil {
		return portable.ErrCopy
	}
	return syncFolder(output)
}

func syncFolder(path string) error {
	dir, e := os.Open(path)
	if e != nil {
		return portable.ErrCopy
	}
	defer dir.Close()
	if dir.Sync() != nil {
		return portable.ErrCopy
	}
	return nil
}

// unpackCopy は専用の新規領域にだけ展開する。復号と内容の照合が済むまで控えを作らない。
func unpackCopy(input, staging, keyPath, key string) error {
	id, e := generationID(key)
	if e != nil || !privateFolder(input) || !privateFolder(staging) {
		return portable.ErrCopy
	}
	secret, e := age.ParseX25519Identity(keyLine(keyPath))
	if e != nil {
		return portable.ErrCopy
	}
	src, e := openPrivate(filepath.Join(input, key+".age"))
	if e != nil {
		return portable.ErrCopy
	}
	defer src.Close()
	root := filepath.Join(staging, key)
	if os.Mkdir(root, 0700) != nil {
		return portable.ErrCopy
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(root)
		}
	}()
	archive := filepath.Join(root, "archive", "private")
	witness := filepath.Join(root, "witness", "private")
	if os.MkdirAll(archive, 0700) != nil || os.MkdirAll(witness, 0700) != nil {
		return portable.ErrCopy
	}
	f, e := os.CreateTemp(archive, ".pending-*")
	if e != nil {
		return portable.ErrCopy
	}
	p, e := portable.Decrypt(src, secret, id, f)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return portable.ErrCopy
	}
	if os.Rename(f.Name(), filepath.Join(archive, fmt.Sprintf("%x.dump", p.Dump))) != nil {
		return portable.ErrCopy
	}
	saved, e := savePoint(archive, witness, p)
	if e != nil || saved != id || syncFolder(root) != nil || syncFolder(staging) != nil {
		return portable.ErrCopy
	}
	complete = true
	return nil
}
