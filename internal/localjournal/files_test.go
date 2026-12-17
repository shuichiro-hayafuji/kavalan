package localjournal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateAppend(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if Independent(a, b) != nil || Independent(a, a) == nil {
		t.Fatal("保存先の独立性")
	}
	if !Empty(a) || Append(a, 1, []byte("one")) != nil || Append(a, 1, []byte("two")) == nil {
		t.Fatal("連番の再利用")
	}
	if data, e := Read(a, 1); e != nil || string(data) != "one" {
		t.Fatal(e)
	}
	if err := os.Symlink(filepath.Join(a, Name(1)), filepath.Join(b, Name(1))); err != nil {
		t.Fatal(err)
	}
	if _, e := Read(b, 1); e == nil {
		t.Fatal("リンクを読み込んだ")
	}
	if _, e := Count(b); e == nil {
		t.Fatal("リンクを有効な記録と判定")
	}
}

func TestReplacedDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if Append(link, 1, []byte("fake")) == nil || !Empty(dir) {
		t.Fatal("別の保存先に書き込んだ")
	}
	if err := Append(dir, 1, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(link, 1); err == nil {
		t.Fatal("別の保存先を読み込んだ")
	}
}
