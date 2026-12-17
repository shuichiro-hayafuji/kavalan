package portable

import (
	"bytes"
	"crypto/sha256"
	"os"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/shuichiro-hayafuji/kavalan/internal/recovery"
)

func identity(t *testing.T) *age.X25519Identity {
	t.Helper()
	k, e := age.GenerateX25519Identity()
	if e != nil {
		t.Fatal(e)
	}
	return k
}

func generation(t *testing.T, dir string) (recovery.Point, recovery.Digest, []byte) {
	t.Helper()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	raw := bytes.Repeat([]byte("private-dump"), 24000)
	now := time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC)
	p := recovery.Point{Captured: now, Completed: now.Add(time.Minute), Dump: sha256.Sum256(raw), Inventory: recovery.Inventory{Count: 2, Rows: sha256.Sum256([]byte("rows")), Photos: map[string]recovery.Digest{"private-photo": sha256.Sum256([]byte("photo"))}}}
	id, e := p.SaveManifest(dir)
	if e != nil {
		t.Fatal(e)
	}
	return p, id, raw
}

func TestGenerationCopy(t *testing.T) {
	dir := t.TempDir()
	p, id, raw := generation(t, dir)
	k := identity(t)
	var out bytes.Buffer
	if err := Encrypt(&out, k.Recipient(), id, p, bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	data := out.Bytes()
	if bytes.Contains(data, []byte("private-")) || bytes.Contains(data, id[:]) {
		t.Fatal("visible payload")
	}
	var restored bytes.Buffer
	got, e := Decrypt(bytes.NewReader(data), k, id, &restored)
	if e != nil || !bytes.Equal(restored.Bytes(), raw) || got.Inventory.Photos["private-photo"] != p.Inventory.Photos["private-photo"] {
		t.Fatal("round trip", e)
	}
	other := p
	other.Completed = other.Completed.Add(time.Minute)
	wrong, e := other.SaveManifest(dir)
	if e != nil {
		t.Fatal(e)
	}
	changed := bytes.Clone(data)
	changed[len(changed)-1] ^= 1
	for _, tc := range []struct {
		name     string
		key      *age.X25519Identity
		expected recovery.Digest
		input    []byte
	}{
		{"key", identity(t), id, data}, {"generation", k, wrong, data}, {"truncated", k, id, data[:len(data)-1]}, {"changed", k, id, changed}, {"extra", k, id, append(bytes.Clone(data), 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restored.Reset()
			if p, e := Decrypt(bytes.NewReader(tc.input), tc.key, tc.expected, &restored); e != ErrCopy || !p.Completed.IsZero() {
				t.Fatal("accepted")
			}
		})
	}
	for _, input := range [][]byte{nil, raw[:len(raw)-1]} {
		out.Reset()
		if Encrypt(&out, k.Recipient(), id, p, bytes.NewReader(input)) != ErrCopy {
			t.Fatal("invalid dump")
		}
	}
}
