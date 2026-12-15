package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 実際のCLIを別プロセスで起動し、元の主系が参照できなくても復元できることを確かめる。
func TestRecoveryCLI(t *testing.T) {
	dir := func() string {
		p := t.TempDir()
		if e := os.Chmod(p, 0700); e != nil {
			t.Fatal(e)
		}
		return p
	}
	primary, backup, target := dir(), dir(), dir()
	const date = "2032-02-15"
	initial := consult.Snapshot{Version: "initial", Start: date, End: "2032-03-14", Opening: 97, Anchor: 15}
	b, e := consult.OpenLocalBook(primary, backup, initial)
	if e != nil {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 16, 16))); e != nil {
		t.Fatal(e)
	}
	for i, d := range []consult.DayChange{
		{OperationID: "weight", Date: date, Grams: 60000},
		{OperationID: "receipt", Date: date, Photo: buf.Bytes()},
		{OperationID: "correction", Date: date, OriginalDate: date, Grams: 61234},
	} {
		d.Revision = i
		if _, e := b.SaveDay(d); e != nil {
			t.Fatal(e)
		}
	}
	binary := filepath.Join(dir(), "recovery")
	if out, e := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".").CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	execute := func(in []byte, args ...string) []byte {
		t.Helper()
		c := exec.CommandContext(t.Context(), binary, args...)
		c.Stdin = bytes.NewReader(in)
		out, e := c.Output()
		if e != nil {
			t.Fatal(args[0], e)
		}
		return out
	}
	t.Run("automatic", func(t *testing.T) {
		p, z, w, dest := dir(), dir(), dir(), dir()
		auto, e := consult.OpenWitnessedBook(p, z, w, initial)
		if e != nil {
			t.Fatal(e)
		}
		photo := consult.DayChange{OperationID: "receipt", Date: date, Photo: buf.Bytes()}
		if _, e := auto.SaveDay(photo); e != nil {
			t.Fatal(e)
		}
		expected := execute(nil, "checkpoint", p, z)
		got := execute(nil, "restore-auto", dest, z, w)
		if !bytes.Equal(got, expected) {
			t.Fatal("automated restore mismatch")
		}
		rebuilt, e := consult.OpenWitnessedBook(dest, z, w, consult.Snapshot{})
		if e != nil {
			t.Fatal(e)
		}
		if rev, e := rebuilt.SaveDay(photo); e != nil || rev != 1 {
			t.Fatal("retry", e)
		}
	})
	expected := execute(nil, "checkpoint", primary, backup)
	var point consult.RecoveryPoint
	if json.Unmarshal(expected, &point) != nil || point.DayRevision != 3 || point.Records != 4 || point.Photos != 1 || point.Weights != 1 {
		t.Fatal("incomplete report")
	}
	// 正しい照合情報に余計なキーや別のJSONを足しても復元を始めない。
	for _, raw := range [][]byte{nil, bytes.Join([][]byte{expected, expected}, nil), bytes.Replace(expected, []byte("{"), []byte(`{"unknown":1,`), 1), bytes.Join([][]byte{expected, bytes.Repeat([]byte(" "), 4097)}, nil)} {
		if run([]string{"restore", target, backup}, bytes.NewReader(raw), io.Discard) == nil {
			t.Fatal("invalid checkpoint accepted")
		}
	}
	if e := os.Rename(primary, primary+"-offline"); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if err := os.Rename(primary+"-offline", primary); err != nil {
			t.Error(err)
		}
	})
	if actual := execute(expected, "restore", target, backup); !bytes.Equal(expected, actual) {
		t.Fatal("different recovery report")
	}
	if actual := execute(nil, "checkpoint", target, backup); !bytes.Equal(expected, actual) {
		t.Fatal("different restored state")
	}
	restored, e := consult.OpenLocalBook(target, backup, consult.Snapshot{})
	if e != nil {
		t.Fatal(e)
	}
	day, e := restored.Day(date)
	if e != nil || day.Grams != 61234 || len(day.Photos) != 1 || day.Revision != 3 {
		t.Fatal("incorrect day")
	}
}
