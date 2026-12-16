package recovery

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func privateStore(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestManifest(t *testing.T) {
	dir := privateStore(t)
	p := sample()
	data, err := encodeManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	id := sha256.Sum256(data)
	write := func(path string, b []byte) {
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(key Digest) {
		t.Helper()
		if _, err := LoadManifest(dir, key); err != ErrManifest {
			t.Fatal("accepted manifest", err)
		}
	}
	write(filepath.Join(dir, ".pending-interrupted"), data)
	reject(id)
	t.Run("concurrent", func(t *testing.T) {
		for i := 0; i < 4; i++ {
			t.Run("retry", func(t *testing.T) {
				t.Parallel()
				if got, err := p.SaveManifest(dir); err != nil || got != id {
					t.Fatal(err)
				}
			})
		}
	})
	got, err := LoadManifest(dir, id)
	if err != nil || !got.Captured.Equal(p.Captured) || !got.Completed.Equal(p.Completed) || got.Inventory.Photos["photo"] != p.Inventory.Photos["photo"] {
		t.Fatal("roundtrip", err)
	}
	for _, b := range [][]byte{data[:5], bytes.Replace(data, []byte(`"Version":1`), []byte(`"Version":2`), 1), bytes.Replace(data, []byte(`"Version":1`), []byte(`"Version":1,"Version":1`), 1)} {
		key := sha256.Sum256(b)
		write(manifestPath(dir, key), b)
		reject(key)
	}
	path := manifestPath(dir, id)
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	reject(id)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	write(path, []byte("changed"))
	reject(id)
	if _, err := p.SaveManifest(dir); err != ErrManifest {
		t.Fatal("overwrote corruption")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, ".pending-interrupted"), path); err != nil {
		t.Fatal(err)
	}
	reject(id)
}

func TestManifestInvalid(t *testing.T) {
	dir := privateStore(t)
	for _, change := range []func(*Point){
		func(p *Point) { p.Completed = p.Captured.Add(-1) },
		func(p *Point) { p.Inventory.Photos = nil },
		func(p *Point) { p.Inventory.Photos["\xff"] = digest("photo") },
		func(p *Point) { p.Inventory.Photos["photo"] = Digest{} },
	} {
		p := sample()
		change(&p)
		if _, err := p.SaveManifest(dir); err != ErrManifest {
			t.Fatal("invalid point")
		}
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := sample().SaveManifest(dir); err != ErrManifest {
		t.Fatal("public directory")
	}
}
