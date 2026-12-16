package consult

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func copyPrefix(t *testing.T, from string, n int) string {
	t.Helper()
	d := privateDir(t)
	for i := 1; i <= n; i++ {
		data, e := os.ReadFile(filepath.Join(from, fileName(i)))
		if e != nil {
			t.Fatal(e)
		}
		if e := put(d, i, data); e != nil {
			t.Fatal(e)
		}
	}
	return d
}

func TestWitnessedSaves(t *testing.T) {
	p, z, w := privateDir(t), privateDir(t), privateDir(t)
	book, e := OpenWitnessedBook(p, z, w, fixture())
	if e != nil {
		t.Fatal(e)
	}
	b, _, choice := appFixture(t)
	b.journal = book.journal
	adopted, e := b.Adopt(choice)
	if e != nil {
		t.Fatal(e)
	}
	photo := DayChange{Date: "2032-02-13", OperationID: "photo", Photo: receiptImage(t)}
	if _, e := b.SaveDay(photo); e != nil {
		t.Fatal(e)
	}
	c := stageTest(t, b, -9, "last")
	saved, e := b.Import(c)
	if e != nil {
		t.Fatal(e)
	}
	if n, e := records(w); e != nil || n != 4 {
		t.Fatal(n, e)
	}
	for i := 1; i <= 4; i++ {
		sealed, e := os.ReadFile(filepath.Join(z, fileName(i)))
		if e != nil {
			t.Fatal(e)
		}
		_, data, ok := bytes.Cut(sealed, []byte("\n"))
		if !ok || !matchesWitness(w, i, sum(data)) {
			t.Fatal("incorrect proof", i)
		}
	}
	target := privateDir(t)
	point, e := RestoreWitnessed(target, z, w)
	if e != nil || point.Records != 4 || point.Photos != 1 || point.JournalSHA256 != b.journal.previous {
		t.Fatal(point, e)
	}
	recovered, e := OpenWitnessedBook(target, z, w, Snapshot{})
	if e != nil || !reflect.DeepEqual(recovered.Snapshot(), b.Snapshot()) || !reflect.DeepEqual(recovered.daily, b.daily) {
		t.Fatal("restore", e)
	}
	if again, e := recovered.Adopt(choice); e != nil || !reflect.DeepEqual(again, adopted) {
		t.Fatal("adoption", e)
	}
	if again, e := recovered.Import(c); e != nil || !reflect.DeepEqual(again, saved) {
		t.Fatal("import", e)
	}
	if rev, e := recovered.SaveDay(photo); e != nil || rev != 1 {
		t.Fatal("photo", e)
	}
	if n, e := records(w); e != nil || n != 4 {
		t.Fatal("duplicate", n, e)
	}
	if _, e := recovered.SaveDay(DayChange{Date: photo.Date, OperationID: "weight", Revision: 1, Grams: 65000}); e != nil || !matchesWitness(w, 5, recovered.journal.previous) {
		t.Fatal("append", e)
	}
}

func TestWitnessedInterruption(t *testing.T) {
	for _, where := range []string{"backup", "primary", "witness"} {
		t.Run(where, func(t *testing.T) {
			p, z, w := privateDir(t), privateDir(t), privateDir(t)
			b, e := OpenWitnessedBook(p, z, w, fixture())
			if e != nil {
				t.Fatal(e)
			}
			c := stageTest(t, b, -8, "attempt")
			switch where {
			case "backup":
				b.journal.backup = filepath.Join(z, "absent")
			case "primary":
				b.journal.primary = copyPrefix(t, p, 1)
				if e := put(b.journal.primary, 2, []byte("occupied")); e != nil {
					t.Fatal(e)
				}
			case "witness":
				// 前回分は読めても、次の連番への公開が失敗する場合。
				b.journal.witness = copyPrefix(t, w, 1)
				if e := put(b.journal.witness, 2, []byte("occupied")); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := b.Import(c); !errors.Is(e, ErrRecovery) || b.Snapshot().Version != "v1" {
				t.Fatal("false success", e)
			}
			if _, e := b.SaveDay(DayChange{OperationID: "later", Date: "2032-02-15", Grams: 63000}); !errors.Is(e, ErrRecovery) {
				t.Fatal("fence", e)
			}
			if where != "backup" {
				dest := privateDir(t)
				if _, e := RestoreWitnessed(dest, z, w); !errors.Is(e, ErrRecovery) {
					t.Fatal("unconfirmed restore")
				}
				if _, e := OpenWitnessedBook(dest, z, w, fixture()); !errors.Is(e, ErrRecovery) {
					t.Fatal("unconfirmed cold start")
				}
				if n, e := records(dest); n != 0 || e != nil {
					t.Fatal("partial restore")
				}
			}
			restored, e := OpenWitnessedBook(p, z, w, fixture())
			if e != nil {
				t.Fatal(e)
			}
			if where == "backup" {
				if restored.Snapshot().Version != "v1" || restored.journal.sequence != 1 {
					t.Fatal("phantom commit")
				}
				return
			}
			if _, e := restored.Import(c); e != nil || restored.journal.sequence != 2 || !matchesWitness(w, 2, restored.journal.previous) {
				t.Fatal("replay", e)
			}
		})
	}
}

func TestWitnessDivergence(t *testing.T) {
	p, z, w := privateDir(t), privateDir(t), privateDir(t)
	b, e := OpenWitnessedBook(p, z, w, fixture())
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"first", "second"} {
		if _, e := b.Import(stageTest(t, b, -int64(len(id)), id)); e != nil {
			t.Fatal(e)
		}
	}
	// 主系と復元用が同時に同じ旧版まで戻っても、照合先の末尾で検出する。
	if _, e := OpenWitnessedBook(copyPrefix(t, p, 2), copyPrefix(t, z, 2), w, fixture()); !errors.Is(e, ErrRecovery) {
		t.Fatal("lost tail")
	}
	if _, e := OpenWitnessedBook(privateDir(t), privateDir(t), w, fixture()); !errors.Is(e, ErrRecovery) {
		t.Fatal("accidental initialization")
	}
	if _, e := OpenLocalBook(p, z, fixture()); !errors.Is(e, ErrRecovery) {
		t.Fatal("downgrade")
	}
	for _, dir := range []string{"", p, z, copyPrefix(t, w, 1)} {
		if _, e := OpenWitnessedBook(p, z, dir, fixture()); !errors.Is(e, ErrRecovery) {
			t.Fatal("invalid witness")
		}
	}
	bad := copyPrefix(t, w, 2)
	if e := put(bad, 3, bytes.Repeat([]byte("0"), 64)); e != nil {
		t.Fatal(e)
	}
	dest := privateDir(t)
	if _, e := OpenWitnessedBook(dest, z, bad, fixture()); !errors.Is(e, ErrRecovery) {
		t.Fatal("divergent proof")
	}
	if n, e := records(dest); e != nil || n != 0 {
		t.Fatal("partial writes", n, e)
	}
	if _, e := RestoreWitnessed(p, z, w); !errors.Is(e, ErrRecovery) {
		t.Fatal("occupied destination")
	}
}

func TestWitnessRequiresPreviousRecord(t *testing.T) {
	for _, where := range []string{"primary", "backup", "witness"} {
		t.Run(where, func(t *testing.T) {
			b, e := OpenWitnessedBook(privateDir(t), privateDir(t), privateDir(t), fixture())
			if e != nil {
				t.Fatal(e)
			}
			empty := privateDir(t)
			switch where {
			case "primary":
				b.journal.primary = empty
			case "backup":
				b.journal.backup = empty
			case "witness":
				b.journal.witness = empty
			}
			if _, err := b.Import(stageTest(t, b, -12, "next")); !errors.Is(err, ErrRecovery) {
				t.Fatal("missing predecessor")
			}
			if n, err := records(empty); err != nil || n != 0 {
				t.Fatal("gap")
			}
		})
	}
}
