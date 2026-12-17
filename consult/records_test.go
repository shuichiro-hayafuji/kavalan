package consult

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

type testRecord struct {
	op          string
	data, photo []byte
}
type memoryRecords []testRecord

func (m *memoryRecords) Load(ctx context.Context, visit func(int, string, []byte, []byte) error) error {
	for i, r := range *m {
		if err := visit(i+1, r.op, r.data, r.photo); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func (m *memoryRecords) Append(ctx context.Context, n int, op string, data, photo []byte) (bool, error) {
	if n != len(*m)+1 {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	*m = append(*m, testRecord{op, data, photo})
	return true, nil
}

func TestStoredAdoption(t *testing.T) {
	ctx := t.Context()
	seed := fixture()
	var store memoryRecords
	b, err := OpenStoredBook(ctx, &store, &seed)
	if err != nil {
		t.Fatal(err)
	}
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	th, err := b.thread(id)
	if err != nil {
		t.Fatal(err)
	}
	r, err := th.Discuss(ctx, b.Snapshot(), 0, "2案を比較して", twoOptions)
	if err != nil || len(store) != 1 {
		t.Fatal(err)
	}
	c := Choice{ThreadID: id, Version: r.Version, OperationID: "adopt", Revision: r.Revision, Number: 2}
	want, err := b.Adopt(c)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := OpenStoredBook(ctx, &store, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := restored.Adopt(c)
	if err != nil || !reflect.DeepEqual(want, got) || len(store) != 2 || !reflect.DeepEqual(b.Snapshot(), restored.Snapshot()) {
		t.Fatal("adoption", err)
	}
	c.Number = 1
	if _, err = restored.Adopt(c); err != ErrConflict {
		t.Fatal(err)
	}
	store[1].op = "changed"
	if _, err = OpenStoredBook(ctx, &store, &seed); err != ErrRecovery {
		t.Fatal(err)
	}
	store[1].op = "adopt"
	var row entry
	if err = json.Unmarshal(store[1].data, &row); err != nil {
		t.Fatal(err)
	}
	row.Sequence++
	store[1].data, err = json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = OpenStoredBook(ctx, &store, nil); err != ErrRecovery {
		t.Fatal(err)
	}
}

func TestTransferLocal(t *testing.T) {
	primary, backup := privateDir(t), privateDir(t)
	b := openTest(t, primary, backup)
	c := stageTest(t, b, -15, "saved")
	want, err := b.Import(c)
	if err != nil {
		t.Fatal(err)
	}
	var dst memoryRecords
	if _, err = TransferLocal(t.Context(), primary, backup, privateDir(t), &dst); err != ErrRecovery || len(dst) != 0 {
		t.Fatal("witness", err)
	}
	if _, err = TransferLocal(t.Context(), primary, backup, "", &dst); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenStoredBook(t.Context(), &dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := restored.Import(c); err != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("retry", err)
	}
	if _, err = b.Import(stageTest(t, b, -16, "updated")); err != nil {
		t.Fatal(err)
	}
	var stale memoryRecords
	if _, err = TransferLocal(t.Context(), primary, copyPrefix(t, backup, 2), "", &stale); err != ErrRecovery || len(stale) != 0 {
		t.Fatal("incomplete source", err)
	}
}

type photoStore struct {
	memoryRecords
	reads int
}

func (s *photoStore) ReadPhoto(ctx context.Context, n int) ([]byte, error) {
	s.reads++
	return s.memoryRecords[n-1].photo, ctx.Err()
}

func TestPhotoRecordIndex(t *testing.T) {
	ctx := t.Context()
	seed := fixture()
	store := new(photoStore)
	b, err := OpenStoredBook(ctx, store, &seed)
	if err != nil {
		t.Fatal(err)
	}
	const day = "2032-02-15"
	if _, err = b.SaveDay(DayChange{Date: day, OperationID: "w", Grams: 63000}); err != nil {
		t.Fatal(err)
	}
	img := receiptImage(t)
	id := sum(img)
	cmd := DayChange{Date: day, OperationID: "p", Revision: 1, Photo: img}
	if _, err = b.SaveDay(cmd); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenStoredBook(ctx, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, book := range []*Book{b, restored} {
		if len(book.daily.originals) != 0 || book.daily.photoRecords[id] != 3 {
			t.Fatal("index")
		}
		calls := store.reads
		if data, e := book.readPhoto(ctx, "unknown"); e != nil || data != nil || store.reads != calls {
			t.Fatal("unknown")
		}
		cmd.OperationID = "duplicate"
		cmd.Revision = 2
		if _, e := book.SaveDay(cmd); e != ErrConflict {
			t.Fatal("duplicate", e)
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if data, e := book.readPhoto(canceled, id); e != ErrRecovery || data != nil {
			t.Fatal("canceled")
		}
		if p, e := book.recoveryPoint(ctx); e != nil || p.Photos != 1 {
			t.Fatal("checkpoint", e)
		}
	}
	for _, bad := range [][]byte{nil, []byte("broken")} {
		store.memoryRecords[2].photo = bad
		if _, e := restored.recoveryPoint(ctx); e != ErrRecovery {
			t.Fatal("bad checkpoint")
		}
	}
}

type borrowedPhotos struct{ *memoryRecords }

func (s borrowedPhotos) Load(ctx context.Context, visit func(int, string, []byte, []byte) error) error {
	return s.memoryRecords.Load(ctx, func(n int, op string, payload, photo []byte) error {
		borrowed := bytes.Clone(photo)
		err := visit(n, op, payload, borrowed)
		clear(borrowed)
		return err
	})
}

func TestPhotoBufferReleasedAfterVisit(t *testing.T) {
	ctx := t.Context()
	store := new(photoStore)
	seed := fixture()
	original, err := OpenStoredBook(ctx, store, &seed)
	if err != nil {
		t.Fatal(err)
	}
	data := receiptImage(t)
	if _, e := original.SaveDay(DayChange{Date: "2032-02-15", OperationID: "photo", Photo: data}); e != nil {
		t.Fatal(e)
	}
	borrowed := borrowedPhotos{&store.memoryRecords}
	indexed := struct {
		borrowedPhotos
		PhotoReader
	}{borrowed, store}
	for _, source := range []RecordStore{borrowed, indexed} {
		b, e := OpenStoredBook(ctx, source, nil)
		if e != nil {
			t.Fatal(e)
		}
		got, e := b.readPhoto(ctx, sum(data))
		if e != nil || !bytes.Equal(got, data) {
			t.Fatal("expired buffer", e)
		}
	}
}
