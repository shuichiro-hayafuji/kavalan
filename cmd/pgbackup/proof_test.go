package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

func testPrivate(t *testing.T) string {
	d := t.TempDir()
	if e := os.Chmod(d, 0700); e != nil {
		t.Fatal(e)
	}
	return d
}

func fixturePoint(n int) recovery.Point {
	at := time.Date(2032, 12, 31, 0, n, 0, 0, time.UTC)
	return recovery.Point{Captured: at, Completed: at.Add(time.Second), Dump: recovery.Digest{byte(n)}, Inventory: recovery.Inventory{Rows: recovery.Digest{1}, Photos: map[string]recovery.Digest{}}}
}

func TestProofHistory(t *testing.T) {
	archive, dir := testPrivate(t), testPrivate(t)
	latest := filepath.Join(dir, "latest")
	original := fixturePoint(1)
	data := []byte("legacy")
	original.Dump = sha256.Sum256(data)
	if err := os.WriteFile(filepath.Join(archive, fmt.Sprintf("%x.dump", original.Dump)), data, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := original.SaveManifest(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(latest, first[:], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := savePoint(archive, dir, fixturePoint(2)); err == nil {
		t.Fatal("implicit migration")
	}
	if err := migrateLatest(archive, dir, fmt.Sprintf("%x", first), original.Completed); err != nil {
		t.Fatal(err)
	}
	second, err := savePoint(archive, dir, fixturePoint(2))
	if err != nil {
		t.Fatal(err)
	}
	if got, e := savePoint(archive, dir, fixturePoint(2)); e != nil || got != second {
		t.Fatal("retry", e)
	}
	if _, e := savePoint(archive, dir, fixturePoint(1)); e == nil {
		t.Fatal("rollback")
	}
	third, err := fixturePoint(3).SaveManifest(archive)
	if err != nil {
		t.Fatal(err)
	}
	path := proofPath(dir, third)
	if err = os.WriteFile(path, first[:], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = savePoint(archive, dir, fixturePoint(3)); err == nil {
		t.Fatal("collision")
	}
	if got, e := readProof(path); e != nil || got != first {
		t.Fatal("overwritten")
	}
	if got, e := readProof(latest); e != nil || got != second {
		t.Fatal("advanced")
	}
	if err = os.WriteFile(latest, []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = savePoint(archive, dir, fixturePoint(4)); err == nil {
		t.Fatal("truncated")
	}
	for i, id := range []recovery.Digest{first, second} {
		got, e := readProof(proofPath(dir, id))
		if e != nil || got != id {
			t.Fatal(i, e)
		}
		p, e := recovery.LoadManifest(archive, got)
		if e != nil || !p.Captured.Equal(fixturePoint(i+1).Captured) {
			t.Fatal(i, e)
		}
	}
}

func TestProofFirstCapture(t *testing.T) {
	archive, dir := testPrivate(t), testPrivate(t)
	id, e := savePoint(archive, dir, fixturePoint(1))
	if e != nil {
		t.Fatal(e)
	}
	latest := filepath.Join(dir, "latest")
	if got, e := readProof(latest); e != nil || got != id {
		t.Fatal(e)
	}
	other := fixturePoint(1)
	other.Dump[0]++
	if _, e = savePoint(archive, dir, other); e == nil {
		t.Fatal("time collision")
	}
	path := proofPath(dir, id)
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(latest, path); e != nil {
		t.Fatal(e)
	}
	if _, e = savePoint(archive, dir, fixturePoint(2)); e == nil {
		t.Fatal("link")
	}
	if got, e := readProof(latest); e != nil || got != id {
		t.Fatal("advanced")
	}
	if e = os.Remove(latest); e != nil {
		t.Fatal(e)
	}
	if _, e = savePoint(archive, dir, fixturePoint(3)); e == nil {
		t.Fatal("lost latest")
	}
}

func TestSelectedPoint(t *testing.T) {
	archive, dir := testPrivate(t), testPrivate(t)
	first, e := savePoint(archive, dir, fixturePoint(1))
	if e != nil {
		t.Fatal(e)
	}
	second, e := savePoint(archive, dir, fixturePoint(2))
	if e != nil {
		t.Fatal(e)
	}
	key := fmt.Sprintf("%x", first)
	p, e := selectedPoint(archive, dir, key)
	if e != nil || p.Dump != fixturePoint(1).Dump || p.CheckArchive(p.Captured.Add(25*time.Hour), nil) != recovery.ErrExpired {
		t.Fatal(e)
	}
	for _, bad := range []string{"", key[:63], strings.ToUpper(key), "../" + key, strings.Repeat("0", 64), strings.Repeat("!", 64)} {
		if _, e = selectedPoint(archive, dir, bad); e == nil {
			t.Fatal("invalid choice")
		}
	}
	if e = os.WriteFile(proofPath(dir, first), second[:], 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = selectedPoint(archive, dir, key); e == nil {
		t.Fatal("substitution")
	}
	if e = os.Remove(proofPath(dir, first)); e != nil {
		t.Fatal(e)
	}
	if _, e = selectedPoint(archive, dir, key); e == nil {
		t.Fatal("missing proof")
	}
	if run("restore", key, key) == nil || run("capture-owner", key) == nil {
		t.Fatal("args")
	}
}
