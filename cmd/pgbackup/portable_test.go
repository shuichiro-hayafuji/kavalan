package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery/portable"
)

func TestOfflineGeneration(t *testing.T) {
	archive, witness, copyDir, stage, keys := testPrivate(t), testPrivate(t), testPrivate(t), testPrivate(t), testPrivate(t)
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := fixturePoint(1)
	data := bytes.Repeat([]byte("fixture"), 35000)
	p.Dump = sha256.Sum256(data)
	name := fmt.Sprintf("%x.dump", p.Dump)
	dump := filepath.Join(archive, name)
	write(dump, data)
	id, err := savePoint(archive, witness, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = savePoint(archive, witness, fixturePoint(2)); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%x", id)
	secret, e := age.GenerateX25519Identity()
	if e != nil {
		t.Fatal(e)
	}
	public := filepath.Join(keys, "recipient")
	private := filepath.Join(keys, "identity")
	write(public, []byte(secret.Recipient().String()+"\n"))
	export := func() error { return exportCopy(archive, witness, copyDir, public, key) }
	open := func() error { return unpackCopy(copyDir, stage, private, key) }
	empty := func(dir string) {
		t.Helper()
		if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
			t.Fatal("partial output", e)
		}
	}
	write(dump, data[:20])
	if export() != portable.ErrCopy {
		t.Fatal("invalid dump")
	}
	empty(copyDir)
	write(dump, data)
	if export() != nil || export() != portable.ErrCopy {
		t.Fatal("export overwrite")
	}
	if open() != portable.ErrCopy {
		t.Fatal("missing identity")
	}
	write(private, []byte(secret.String()))
	if os.Chmod(private, 0644) != nil || open() != portable.ErrCopy {
		t.Fatal("shared key")
	}
	if os.Chmod(private, 0600) != nil {
		t.Fatal("permissions")
	}
	link := private + "-link"
	if os.Symlink(private, link) != nil || unpackCopy(copyDir, stage, link, key) != portable.ErrCopy {
		t.Fatal("key link")
	}
	path := filepath.Join(copyDir, key+".age")
	sealed, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	write(path, sealed[:len(sealed)-1])
	if open() != portable.ErrCopy {
		t.Fatal("truncated")
	}
	empty(stage)
	write(path, sealed)
	if open() != nil || open() != portable.ErrCopy {
		t.Fatal("restore overwrite")
	}
	root := filepath.Join(stage, key)
	a := filepath.Join(root, "archive", "private")
	w := filepath.Join(root, "witness", "private")
	restored, e := selectedPoint(a, w, key)
	b, readErr := os.ReadFile(filepath.Join(a, name))
	if e != nil || readErr != nil || restored.Dump != p.Dump || !bytes.Equal(data, b) {
		t.Fatal("restore")
	}
	original, e := readProof(filepath.Join(witness, "latest"))
	if e != nil || original == id {
		t.Fatal("source changed")
	}
}
