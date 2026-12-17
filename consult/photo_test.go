package consult

import (
	"sync"
	"testing"
	"time"
)

func TestPhotoValidationDoesNotBlockBook(t *testing.T) {
	for _, sameID := range []bool{false, true} {
		b, e := NewBook(fixture())
		if e != nil {
			t.Fatal(e)
		}
		photo := DayChange{Date: "2032-02-15", OperationID: "photo", Photo: receiptImage(t)}
		other := DayChange{Date: photo.Date, OperationID: "weight", Grams: 51000}
		want := ErrStale
		if sameID {
			other.OperationID = photo.OperationID
			want = ErrConflict
		}
		started := make(chan struct{})
		ready := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			_, e := b.savePhoto(photo, func(data []byte) string { close(started); <-ready; return decodePhoto(data) })
			result <- e
		}()
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("decode")
		}
		updated := make(chan error, 1)
		go func() {
			if b.Snapshot().Version == "" {
				updated <- ErrRecovery
				return
			}
			if _, err := b.Day(photo.Date); err != nil {
				updated <- err
				return
			}
			_, e := b.SaveDay(other)
			updated <- e
		}()
		select {
		case e := <-updated:
			close(ready)
			if e != nil {
				t.Fatal(e)
			}
		case <-time.After(3 * time.Second):
			close(ready)
			t.Fatal("book locked during decode")
		}
		if e := <-result; e != want {
			t.Fatal(e)
		}
		got, e := b.Day(photo.Date)
		if e != nil || got.Revision != 1 || got.Grams != other.Grams || len(got.Photos) != 0 {
			t.Fatal(got, e)
		}
	}
}

func TestConcurrentPhotoReplay(t *testing.T) {
	b, e := NewBook(fixture())
	if e != nil {
		t.Fatal(e)
	}
	d := DayChange{Date: "2032-02-15", OperationID: "photo", Photo: receiptImage(t)}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if rev, e := b.SaveDay(d); rev != 1 || e != nil {
				t.Error(rev, e)
			}
		})
	}
	wg.Wait()
	if got, e := b.Day(d.Date); e != nil || got.Revision != 1 || len(got.Photos) != 1 {
		t.Fatal(got, e)
	}
	d.OperationID = "other"
	d.Revision = 1
	if _, e := b.SaveDay(d); e != ErrConflict {
		t.Fatal("duplicate", e)
	}
	for _, bad := range [][]byte{{}, d.Photo[:len(d.Photo)-10], make([]byte, (6<<20)+1)} {
		d.Photo = bad
		if _, e := b.SaveDay(d); e != ErrCandidate {
			t.Fatal(e)
		}
	}
}
