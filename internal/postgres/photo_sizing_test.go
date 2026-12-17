//go:build postgreschecks

package postgres

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
)

const trialDay = "2032-02-16"

// ランダムな画素を固定した種から生成する。原本は計測前に解放する。
func trialPhotos(t *testing.T, b *consult.Book) ([]string, int) {
	rng := rand.New(rand.NewSource(42))
	var ids []string
	total := 0
	for i := range 24 {
		img := image.NewRGBA(image.Rect(0, 0, 400, 300))
		_, _ = rng.Read(img.Pix)
		for j := 3; j < len(img.Pix); j += 4 {
			img.Pix[j] = 255
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if b != nil {
			v, err := b.SaveDay(consult.DayChange{OperationID: fmt.Sprintf("p%d", i), Date: trialDay, Revision: i, Photo: buf.Bytes()})
			if err != nil || v != i+1 {
				t.Fatal(i, err)
			}
		}
		ids = append(ids, fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())))
		total += buf.Len()
	}
	return ids, total
}

func retainedHeap() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func measureBook(t *testing.T, store consult.RecordStore, ids []string, foreign *consult.Book) int64 {
	before := retainedHeap()
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	at := time.Now()
	book, err := consult.OpenStoredBook(t.Context(), store, nil)
	elapsed := time.Since(at)
	runtime.ReadMemStats(&end)
	if err != nil {
		t.Fatal(err)
	}
	delta := retainedHeap() - before
	runtime.KeepAlive(book)
	_, indexed := store.(consult.PhotoReader)
	t.Logf("photos=%d indexed=%t open_alloc=%d open_us=%d", len(ids), indexed, end.TotalAlloc-start.TotalAlloc, elapsed.Microseconds())
	day, err := book.Day(trialDay)
	if err != nil || day.Revision != len(ids)+2 || day.Grams != 52300 || len(day.Photos) != len(ids) {
		t.Fatal("count", err)
	}
	handler := func(b *consult.Book) http.Handler {
		return consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, nil)
	}
	own, other := handler(book), handler(foreign)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			for i, id := range ids {
				w := httptest.NewRecorder()
				own.ServeHTTP(w, httptest.NewRequest("GET", "/v1/day?photo="+id, nil))
				if day.Photos[i].ID != id || w.Code != 200 || fmt.Sprintf("%x", sha256.Sum256(w.Body.Bytes())) != id {
					t.Errorf("photo %d", i)
					return
				}
				w = httptest.NewRecorder()
				other.ServeHTTP(w, httptest.NewRequest("GET", "/v1/day?photo="+id, nil))
				if w.Code != 404 || w.Body.Len() != 0 {
					t.Errorf("owner %d", i)
					return
				}
			}
		})
	}
	group.Wait()
	return delta
}

func TestPhotoSizing(t *testing.T) {
	ctx := t.Context()
	var store, foreign *Ledger
	var b *consult.Book
	if os.Getenv("KAVALAN_PHOTO_TRIAL") == "restored" {
		pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=postgres dbname=photo_restore sslmode=disable search_path=photo_trial")
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		store, foreign = NewLedger(pool, owner), NewLedger(pool, other)
	} else {
		c := database(t, "photo_trial")
		if err := Migrate(ctx, c); err != nil {
			t.Fatal(err)
		}
		pool := testPool(t, "photo_trial")
		store, foreign = NewLedger(pool, owner), NewLedger(pool, other)
		seed := sampleBook()
		b = openBook(t, store, &seed)
		openBook(t, foreign, &seed)
	}
	ids, total := trialPhotos(t, b)
	edits := []consult.DayChange{
		{OperationID: "weight", Revision: len(ids), Date: trialDay, Grams: 52000},
		{OperationID: "correction", Revision: len(ids) + 1, Date: trialDay, OriginalDate: trialDay, Grams: 52300},
	}
	if b != nil {
		for _, change := range edits {
			if _, e := b.SaveDay(change); e != nil {
				t.Fatal(e)
			}
		}
	}
	second := openBook(t, foreign, nil)
	openBook(t, store, nil) // 初回接続と大きな行の読み出しを計測から除く。
	// 同じ保存先から任意の原本取得機能だけを隠し、旧方式と比較する。
	eager := measureBook(t, struct {
		consult.RecordStore
		consult.SessionStore
	}{store, store}, ids, second)
	lazy := measureBook(t, store, ids, second)
	t.Logf("photos=%d bytes=%d eager_heap=%d indexed_heap=%d", len(ids), total, eager, lazy)
	if eager-lazy < int64(total)/2 {
		t.Fatal("originals retained")
	}
	// 同じ操作を起動後に再送しても訂正内容と版は変えない。
	reopened := openBook(t, store, nil)
	raw, e := store.ReadPhoto(ctx, 2)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != ids[0] {
		t.Fatal("original", e)
	}
	input := consult.DayChange{OperationID: "p0", Date: trialDay, Photo: raw}
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	at := time.Now()
	v, e := reopened.SaveDay(input)
	elapsed := time.Since(at)
	runtime.ReadMemStats(&end)
	if e != nil || v != 1 {
		t.Fatal("photo replay", e)
	}
	t.Logf("photos=%d replay_alloc=%d replay_us=%d", len(ids), end.TotalAlloc-start.TotalAlloc, elapsed.Microseconds())
	for _, change := range edits {
		if rev, e := reopened.SaveDay(change); e != nil || rev != change.Revision+1 {
			t.Fatal("weight replay", e)
		}
	}
	if d, e := reopened.Day(trialDay); e != nil || d.Revision != len(ids)+2 || d.Grams != 52300 || len(d.Photos) != len(ids) {
		t.Fatal("revision", e)
	}
	input.Photo = raw[:len(raw)-1]
	if _, e := reopened.SaveDay(input); e != consult.ErrConflict {
		t.Fatal("changed replay", e)
	}

}
