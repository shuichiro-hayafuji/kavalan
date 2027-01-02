package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"filippo.io/age"
)

func TestCloudReadback(t *testing.T) {
	archive, witness, folder, keys := testPrivate(t), testPrivate(t), testPrivate(t), testPrivate(t)
	data := bytes.Repeat([]byte("fixture"), 60000)
	hash := sha256.Sum256(data)
	if err := os.WriteFile(filepath.Join(archive, fmt.Sprintf("%x.dump", hash)), data, 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2032, 12, 31, 2, 15, 0, 0, time.FixedZone("JST", 9*3600))
	save := func(at time.Time) string {
		p := fixturePoint(1)
		p.Dump = hash
		p.Captured = at
		p.Completed = at.Add(time.Minute)
		id, err := savePoint(archive, witness, p)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", id)
	}
	expired := save(now.Add(-72 * time.Hour))
	kept := save(now.Add(-72*time.Hour + time.Nanosecond))
	key := save(now.Add(-15 * time.Minute))
	secret, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	public := filepath.Join(keys, "recipient")
	if err = os.WriteFile(public, []byte(secret.Recipient().String()), 0600); err != nil {
		t.Fatal(err)
	}
	if err = exportCopy(archive, witness, folder, public, key); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, key+".age")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(id, candidate string, input io.Reader, want, success bool) {
		t.Helper()
		got, e := checkReadback(archive, witness, folder, id, candidate, input, func() time.Time { return now })
		if got != want || (e == nil) != success {
			t.Fatal(got, e)
		}
	}
	var out bytes.Buffer
	for _, input := range [][]byte{body[:20], body} {
		err := receipt(archive, witness, folder, key, bytes.NewReader(input), &out, func() time.Time { return now })
		if len(input) != len(body) {
			if err == nil || out.Len() != 0 {
				t.Fatal("partial receipt")
			}
		} else if err != nil || out.String() != "2032-12-30T17:00:00Z 2032-12-30T17:15:00Z\n" {
			t.Fatal(out.String(), err)
		}
	}
	check(key, expired, bytes.NewReader(body), true, true)
	check(key, expired, &failedRead{bytes.NewReader(body)}, false, false)
	check(key, kept, bytes.NewReader(body), false, true)
	check(key, key, bytes.NewReader(body), false, true)
	check(kept, expired, bytes.NewReader(body), false, false)
	check(key, "bad", bytes.NewReader(body), false, false)
	corrupt := bytes.Clone(body)
	corrupt[len(body)/2] ^= 1
	for _, b := range [][]byte{nil, body[:len(body)-1], corrupt, append(bytes.Clone(body), 0)} {
		check(key, expired, bytes.NewReader(b), false, false)
	}
	now = now.Add(24*time.Hour - 15*time.Minute)
	check(key, expired, bytes.NewReader(body), false, false)
	now = now.Add(-24*time.Hour + 15*time.Minute)
	changed := io.MultiReader(bytes.NewReader(body), onRead(func() { save(now.Add(-time.Minute)) }))
	check(key, expired, changed, false, false)
	if got, e := os.ReadFile(path); e != nil || !bytes.Equal(got, body) {
		t.Fatal("source changed")
	}
	if _, e := selectedPoint(archive, witness, expired); e != nil {
		t.Fatal("candidate lost")
	}
}

type onRead func()

func (f onRead) Read([]byte) (int, error) { f(); return 0, io.EOF }

// 最後のバイトと同時に転送エラーを返す。
type failedRead struct{ stream *bytes.Reader }

func (b failedRead) Read(p []byte) (int, error) {
	n, e := b.stream.Read(p)
	if b.stream.Len() == 0 {
		return n, io.ErrUnexpectedEOF
	}
	return n, e
}
