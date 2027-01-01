package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

const release = `["https://owner.example.invalid","123-web.apps.googleusercontent.com","123-ios.apps.googleusercontent.com"]`

func TestDraft(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	if err := save(dir, "sample"); err != nil {
		t.Fatal(err)
	}
	write := func() error { return draft(dir, strings.NewReader(release)) }
	if err := write(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "owner.draft.json")
	info, err := os.Lstat(name)
	if err != nil || info.Mode() != 0600 {
		t.Fatal("unsafe output")
	}
	data, err := os.ReadFile(name)
	var o identity.Owner
	if err != nil || json.Unmarshal(data, &o) != nil || o != (identity.Owner{Host: "owner.example.invalid", Subject: "sample", WebClient: "123-web.apps.googleusercontent.com", IOSClient: "123-ios.apps.googleusercontent.com"}) {
		t.Fatal("wrong draft")
	}
	if err := os.WriteFile(filepath.Join(dir, "google-subject.candidate"), []byte("other\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if write() == nil {
		t.Fatal("replaced existing draft")
	}
	after, err := os.ReadFile(name)
	if err != nil || string(after) != string(data) {
		t.Fatal("draft changed")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal("unexpected registration")
	}
}

func TestDraftRejected(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	if err := save(dir, "sample"); err != nil {
		t.Fatal(err)
	}
	reject := func(path, public string) {
		t.Helper()
		if draft(path, strings.NewReader(public)) == nil {
			t.Fatal("unsafe draft")
		}
		if _, err := os.Lstat(filepath.Join(dir, "owner.draft.json")); !os.IsNotExist(err) {
			t.Fatal("unexpected output")
		}
	}
	for _, bad := range []string{"", release + "[]", release + strings.Repeat(" ", 4096), strings.Replace(release, "https:", "http:", 1), strings.Replace(release, "123-web", "123-ios", 1), strings.Replace(release, "]", `,"subject"]`, 1)} {
		reject(dir, bad)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	reject(link, release)
	candidate := filepath.Join(dir, "google-subject.candidate")
	if err := os.Chmod(candidate, 0644); err != nil {
		t.Fatal(err)
	}
	reject(dir, release)
	if err := os.Chmod(candidate, 0600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"x", "missing-newline", "a\nb\n", strings.Repeat("a", 256) + "\n"} {
		if err := os.WriteFile(candidate, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		reject(dir, release)
	}
	if err := os.Rename(candidate, candidate+".old"); err != nil {
		t.Fatal(err)
	}
	reject(dir, release)
	if err := os.WriteFile(candidate+".old", []byte("sample\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(candidate+".old", candidate); err != nil {
		t.Fatal(err)
	}
	reject(dir, release)
}
