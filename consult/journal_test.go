package consult

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func privateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}
func openTest(t *testing.T, p, z string) *Book {
	t.Helper()
	b, err := OpenLocalBook(p, z, fixture())
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func stageTest(t *testing.T, b *Book, n int64, op string) ConfirmImport {
	t.Helper()
	r, err := b.ReviewFacts(Intake{Version: b.Snapshot().Version, Rows: []Candidate{{Fact: Fact{ID: "csv/test", Category: "引落", Date: "2032-02-15", Yen: yen(n), Confidence: "confirmed"}, Evidence: Evidence{Source: "テスト"}, Select: true}}})
	if err != nil || r.ID == "" {
		t.Fatal("review", err)
	}
	return ConfirmImport{r.ID, r.Version, op}
}
func TestRestoreConfirmed(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	original := stageTest(t, b, -7, "one")
	first, err := b.Import(original)
	if err != nil {
		t.Fatal(err)
	}
	corrected := stageTest(t, b, -8, "two")
	second, err := b.Import(corrected)
	if err != nil {
		t.Fatal(err)
	}
	bill := Bill{Card: "A", Payment: "2032-02-15", Amount: 8, Confirmed: true}
	in := ScheduleInput{Version: second.Version, Bills: []Bill{bill}}
	match, err := b.ReviewSchedule(in)
	if err != nil || len(match.Pairs) != 1 {
		t.Fatal("pair", err)
	}
	in.Decisions = []Decision{{CSV: match.Pairs[0].CSV.ID, Scheduled: match.Pairs[0].Scheduled.ID, Choice: "same"}}
	r, err := b.ReviewSchedule(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{r.ID, r.Version, "three"}); err != nil {
		t.Fatal(err)
	}
	want := b.Snapshot()
	before, err := want.Cashflow()
	if err != nil {
		t.Fatal(err)
	}
	restore := privateDir(t)
	for _, dir := range []string{p, restore} {
		recovered := openTest(t, dir, z)
		after, err := recovered.Snapshot().Cashflow()
		if err != nil || !reflect.DeepEqual(want, recovered.Snapshot()) || !reflect.DeepEqual(before, after) {
			t.Fatal("restore", err)
		}
		res, err := recovered.Import(original)
		if err != nil || !reflect.DeepEqual(res, first) || recovered.Snapshot().Version != want.Version {
			t.Fatal("retry", err)
		}
		wrong := corrected
		wrong.OperationID = "one"
		if _, err = recovered.Import(wrong); !errors.Is(err, ErrConflict) {
			t.Fatal("conflict", err)
		}
		if count, err := records(dir); count != 4 || err != nil {
			t.Fatal(count, err)
		}
	}
}
func TestRestoreAdoption(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b, _, c := appFixture(t)
	b.journal = openTest(t, p, z).journal
	saved, err := b.Adopt(c)
	if err != nil {
		t.Fatal(err)
	}
	pending := stageTest(t, b, -9, "draft")
	recovered := openTest(t, privateDir(t), z)
	replay, err := recovered.Adopt(c)
	if err != nil || !reflect.DeepEqual(saved, replay) || !reflect.DeepEqual(recovered.Snapshot(), b.Snapshot()) {
		t.Fatal("budget", err)
	}
	if _, err := recovered.Import(pending); !errors.Is(err, ErrCandidate) {
		t.Fatal("draft", err)
	}
}
func TestJournalInterrupted(t *testing.T) {
	for _, primaryFails := range []bool{true, false} {
		p, z := privateDir(t), privateDir(t)
		b := openTest(t, p, z)
		c := stageTest(t, b, -9, "request")
		if primaryFails {
			// 直前の記録の検証後に主系への書き込みだけが失敗する状況を作る。
			b.journal.primary = copyPrefix(t, p, 1)
			if err := put(b.journal.primary, 2, []byte("occupied")); err != nil {
				t.Fatal(err)
			}
		} else {
			b.journal.backup = filepath.Join(z, "missing")
		}
		if _, err := b.Import(c); !errors.Is(err, ErrRecovery) || b.Snapshot().Version != "v1" {
			t.Fatal("partial commit", err)
		}
		if _, err := b.Import(c); !errors.Is(err, ErrRecovery) {
			t.Fatal("write fence", err)
		}
		restored := openTest(t, p, z)
		if primaryFails {
			if restored.Snapshot().Version == "v1" {
				t.Fatal("missing replay")
			}
			if _, err := restored.Import(c); err != nil {
				t.Fatal(err)
			}
		} else if restored.Snapshot().Version != "v1" {
			t.Fatal("phantom")
		}
	}
}
func TestJournalRefusesDivergence(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	if _, err := OpenLocalBook(p, p, fixture()); !errors.Is(err, ErrRecovery) {
		t.Fatal(err)
	}
	b := openTest(t, p, z)
	old := openTest(t, p, z)
	c := stageTest(t, b, -9, "a")
	if _, err := b.Import(c); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Import(stageTest(t, old, -8, "b")); !errors.Is(err, ErrRecovery) {
		t.Fatal("overwritten", err)
	}
	if _, err := OpenLocalBook(p, privateDir(t), fixture()); !errors.Is(err, ErrRecovery) {
		t.Fatal("lost backup", err)
	}
	if err := os.WriteFile(filepath.Join(z, fileName(2)), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenLocalBook(privateDir(t), z, fixture()); !errors.Is(err, ErrRecovery) {
		t.Fatal("corrupt", err)
	}
}

func TestLocalJournalRequiresPreviousRecord(t *testing.T) {
	for _, dir := range []string{"primary", "backup"} {
		t.Run(dir, func(t *testing.T) {
			p, z := privateDir(t), privateDir(t)
			b := openTest(t, p, z)
			c := stageTest(t, b, -9, "request")
			empty := privateDir(t)
			if dir == "primary" {
				b.journal.primary = empty
			} else {
				b.journal.backup = empty
			}
			if _, err := b.Import(c); !errors.Is(err, ErrRecovery) || b.Snapshot().Version != "v1" {
				t.Fatal("保存先が空なのに保存を通知", err)
			}
			b.journal.primary, b.journal.backup = p, z
			if _, err := b.Import(c); !errors.Is(err, ErrRecovery) {
				t.Fatal("再起動前に書き込みを再開", err)
			}
			for _, path := range []string{p, z, empty} {
				if _, err := os.Stat(filepath.Join(path, fileName(2))); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("途中の版を残した", err)
				}
			}
			if restored := openTest(t, p, z); restored.Snapshot().Version != "v1" {
				t.Fatal("再起動で未保存の操作が復活")
			}
		})
	}
}

func TestBudgetAdoptionAcrossCSVOverlapAndRecovery(t *testing.T) {
	p, z := privateDir(t), privateDir(t)
	b, _, choice := appFixture(t)
	b.journal = openTest(t, p, z).journal

	stage := func(data, op string, statuses ...string) ConfirmImport {
		t.Helper()
		s := b.Snapshot()
		csv, err := s.ParseCSV(CSVInput{s.Version, header + data})
		if err != nil || len(csv.Rows) != len(statuses) {
			t.Fatal("preview", err, len(csv.Rows))
		}
		in := Intake{Version: s.Version}
		for i, row := range csv.Rows {
			if row.Status != statuses[i] {
				t.Fatalf("row %d: %s, want %s", i, row.Status, statuses[i])
			}
			c := row.Candidate
			c.Select = true
			in.Rows = append(in.Rows, c)
		}
		r, err := b.ReviewFacts(in)
		if err != nil || r.ID == "" || !reflect.DeepEqual(s, b.Snapshot()) {
			t.Fatal("review", err)
		}
		return ConfirmImport{r.ID, r.Version, op}
	}

	stale := stage(bank, "draft", "new")
	adoption, err := b.Adopt(choice)
	if err != nil || !reflect.DeepEqual(b.Snapshot().Facts, fixture().Facts) {
		t.Fatal("adopt", err)
	}
	if _, err := b.Import(stale); !errors.Is(err, ErrStale) {
		t.Fatal("stale preview", err)
	}
	first := stage(bank, "first", "new")
	if got, err := b.Import(first); err != nil || got.Count != 1 {
		t.Fatal("first import", err)
	}
	second := stage(card+bank, "second", "new", "registered")
	got, err := b.Import(second)
	if err != nil || got.Count != 1 || got.Current.Forecast.Days[3].Closing != adoption.Current.Forecast.Days[3].Closing+120-30 {
		t.Fatal("overlap", err, got.Count)
	}
	want := b.Snapshot()
	recovered := openTest(t, p, z)
	if replay, err := recovered.Adopt(choice); err != nil || !reflect.DeepEqual(replay, adoption) {
		t.Fatal("adoption replay", err)
	}
	if replay, err := recovered.Import(second); err != nil || !reflect.DeepEqual(replay, got) {
		t.Fatal("import replay", err)
	}
	if !reflect.DeepEqual(recovered.Snapshot(), want) || len(want.Facts) != len(fixture().Facts)+2 ||
		want.Budgets[1].Limit != 10 || want.Budgets[2].Limit != 40 {
		t.Fatal("replay changed facts or adopted limits")
	}
}
