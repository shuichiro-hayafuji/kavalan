package consult

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRecoveryPointMixedRecords(t *testing.T) {
	primary, backup := privateDir(t), privateDir(t)
	b, e := OpenLocalBook(primary, backup, spendingBook(t).Snapshot())
	if e != nil {
		t.Fatal(e)
	}
	const date = "2032-02-13"
	photo := receiptImage(t)
	for _, d := range []DayChange{
		{Date: date, OperationID: "weight", Grams: 65071},
		{Date: date, OperationID: "photo", Revision: 1, Photo: photo},
	} {
		if _, e := b.SaveDay(d); e != nil {
			t.Fatal(e)
		}
	}
	mealCommit(t, b, lunch(sum(photo)))
	c := stageTest(t, b, -7, "before")
	if _, e = b.Import(c); e != nil {
		t.Fatal(e)
	}
	old, e := LocalCheckpoint(primary, backup)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.SaveDay(DayChange{Date: date, OriginalDate: date, Revision: 2, OperationID: "fix-weight", Grams: 66129}); e != nil {
		t.Fatal(e)
	}
	corrected := stageTest(t, b, -9, "corrected")
	ack, e := b.Import(corrected)
	if e != nil {
		t.Fatal(e)
	}
	point, e := LocalCheckpoint(primary, backup)
	if e != nil || point.Records != 7 || point.DayRevision != 3 || point.Photos != 1 || point.Weights != 1 || point.Meals != 1 || point.Purchases != 1 || point.Facts != len(b.Snapshot().Facts) || point.Budgets != len(b.Snapshot().Budgets) || old.ContentSHA256 == point.ContentSHA256 {
		t.Fatal("checkpoint", e, point)
	}
	data, _ := json.Marshal(point)
	for _, private := range []string{"bakery", ":66129", sum(photo), date, "csv/test", ack.Version} {
		if bytes.Contains(data, []byte(private)) {
			t.Fatal("record details in checkpoint")
		}
	}
	target := privateDir(t)
	if e := RestoreCheckpoint(target, backup, old); !errors.Is(e, ErrRecovery) {
		t.Fatal("outdated checkpoint")
	}
	bad := point
	bad.ContentSHA256 = old.ContentSHA256
	if e := RestoreCheckpoint(target, backup, bad); !errors.Is(e, ErrRecovery) {
		t.Fatal("mismatched content")
	}
	if e := RestoreCheckpoint(target, backup, point); e != nil {
		t.Fatal(e)
	}
	if e := RestoreCheckpoint(target, backup, point); !errors.Is(e, ErrRecovery) {
		t.Fatal("target reused")
	}
	rebuilt, e := OpenLocalBook(target, backup, Snapshot{})
	if e != nil {
		t.Fatal(e)
	}
	got := rebuilt.Snapshot()
	if !reflect.DeepEqual(got, b.Snapshot()) || !reflect.DeepEqual(rebuilt.daily, b.daily) || !bytes.Equal(rebuilt.daily.originals[sum(photo)], photo) {
		t.Fatal("mixed records")
	}
	before, e := b.Snapshot().Cashflow()
	if e != nil {
		t.Fatal(e)
	}
	after, e := got.Cashflow()
	if e != nil || !reflect.DeepEqual(after, before) {
		t.Fatal("cashflow mismatch", e)
	}
	if retry, e := rebuilt.Import(corrected); e != nil || !reflect.DeepEqual(retry, ack) {
		t.Fatal("retry", e)
	}
	if current, e := LocalCheckpoint(target, backup); e != nil || current != point {
		t.Fatal("retry changed state")
	}
}

func TestRecoveryPointDetectsLostTail(t *testing.T) {
	p, z, dest := privateDir(t), privateDir(t), privateDir(t)
	b := openTest(t, p, z)
	if _, e := b.Import(stageTest(t, b, -7, "one")); e != nil {
		t.Fatal(e)
	}
	point, e := LocalCheckpoint(p, z)
	if e != nil {
		t.Fatal(e)
	}
	// 末尾を取り除いたコピーは、単独では正常な旧版として再生できる。
	truncated := privateDir(t)
	first, e := os.ReadFile(filepath.Join(z, fileName(1)))
	if e != nil {
		t.Fatal(e)
	}
	if e := put(truncated, 1, first); e != nil {
		t.Fatal(e)
	}
	if _, e := inspectJournal(truncated); e != nil {
		t.Fatal(e)
	}
	if _, e := LocalCheckpoint(truncated, z); !errors.Is(e, ErrRecovery) {
		t.Fatal("missing tail")
	}
	if n, e := records(truncated); e != nil || n != 1 {
		t.Fatal("inspection wrote files")
	}
	if e := RestoreCheckpoint(dest, truncated, point); !errors.Is(e, ErrRecovery) {
		t.Fatal("stale backup")
	}
	if e := put(truncated, 2, []byte("corrupt")); e != nil {
		t.Fatal(e)
	}
	if e := RestoreCheckpoint(dest, truncated, point); !errors.Is(e, ErrRecovery) {
		t.Fatal("corrupt backup")
	}
	if n, e := records(dest); e != nil || n != 0 {
		t.Fatal("destination changed")
	}
	if _, e := LocalCheckpoint(p, p); !errors.Is(e, ErrRecovery) {
		t.Fatal("shared storage")
	}
	if _, e := LocalCheckpoint(privateDir(t), privateDir(t)); !errors.Is(e, ErrRecovery) {
		t.Fatal("empty storage")
	}
}
