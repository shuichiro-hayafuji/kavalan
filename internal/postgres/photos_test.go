//go:build postgreschecks

package postgres

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func fakePhoto(t *testing.T, width int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, 8))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPhotoUpgrade(t *testing.T) {
	ctx := t.Context()
	c := database(t, "photo_upgrade")
	steps, err := load(files)
	if err != nil {
		t.Fatal(err)
	}
	if err = apply(ctx, c, steps[:2]); err != nil {
		t.Fatal(err)
	}
	run(t, c, "INSERT INTO owners(id) VALUES($1)", owner)
	run(t, c, insertRecord, owner, 1, nil)
	original := fakePhoto(t, 12)
	raw, err := json.Marshal(map[string]any{"Day": consult.DayChange{Date: "2032-02-13", Photo: original}})
	if err != nil {
		t.Fatal(err)
	}
	run(t, c, `INSERT INTO records(owner_id,revision,operation_id,payload) VALUES($1,2,'photo',$2)`, owner, raw)
	if err = Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	if scalar(t, c, `SELECT payload->>'PhotoDigest' FROM records WHERE revision=2 AND payload #>> '{Day,Photo}' IS NULL`) != fmt.Sprintf("%x", sha256.Sum256(original)) || scalar(t, c, "SELECT encode(original,'hex') FROM record_photos") != fmt.Sprintf("%x", original) {
		t.Fatal("photo migration")
	}
}

func TestLifeRecords(t *testing.T) {
	ctx := t.Context()
	c := database(t, "life")
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, "life")
	store := NewLedger(pool, owner)
	seed := sampleBook()
	b := openBook(t, store, &seed)
	const day = "2032-02-14"
	original := fakePhoto(t, 10)
	key := fmt.Sprintf("%x", sha256.Sum256(original))
	photo := consult.DayChange{OperationID: "photo", Date: day, Photo: original}
	run(t, c, `ALTER TABLE record_photos ADD CONSTRAINT interrupted CHECK(false)`)
	if _, err := b.SaveDay(photo); err == nil {
		t.Fatal("partial photo")
	}
	run(t, c, "ALTER TABLE record_photos DROP CONSTRAINT interrupted")
	if scalar(t, c, "SELECT count(*)::text FROM records") != "1" {
		t.Fatal("dangling record")
	}
	goal := consult.HealthGoal{HeightMM: 1700, Target: 1800, Burn: 2100, Aim: 55000, Mode: "loss"}
	for i, d := range []consult.DayChange{photo, {OperationID: "weight", Date: day, Grams: 56000, Revision: 1}, {OperationID: "goal", Date: day, Goal: &goal, Revision: 2}} {
		if v, err := b.SaveDay(d); err != nil || v != i+1 {
			t.Fatal(i, err)
		}
	}
	kcal := int64(240)
	lot := consult.Lot{ID: "lot", PhotoID: key, PurchaseID: "buy", Bought: day, Items: []consult.Food{{ID: "bread", Name: "パン", Unit: "個", Units: 1000, Kcal: &kcal}}}
	purchase := consult.Purchase{ID: "buy", BudgetID: "f", Use: day, Method: "card", PaymentID: "payment", Amount: 10, Label: "昼食"}
	in := consult.Intake{Version: seed.Version, Purchase: &consult.PurchaseChange{Purchase: purchase}, Food: &consult.FoodChange{Lot: &lot, Meals: []consult.Meal{{ID: "lunch", Date: day, Slot: "昼", ItemID: "bread", Units: 500}}}}
	r, err := b.ReviewFacts(in)
	if err != nil || r.ID == "" {
		t.Fatal(err)
	}
	cmd := consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "meal"}
	run(t, c, "ALTER TABLE records ADD CONSTRAINT interrupted CHECK(revision<5)")
	if _, err = b.Import(cmd); err == nil {
		t.Fatal("expected failure")
	}
	old := openBook(t, store, nil).Snapshot()
	if len(old.Food.Lots)+len(old.Purchases)+len(old.Food.Meals) != 0 {
		t.Fatal("partial meal")
	}
	run(t, c, "ALTER TABLE records DROP CONSTRAINT interrupted")
	if _, err = b.Import(cmd); err != nil {
		t.Fatal(err)
	}
	restored := openBook(t, store, nil)
	health, err := restored.Health(day)
	if err != nil || health.Goal != goal || health.Average != 56000 {
		t.Fatal("health", err)
	}
	s := restored.Snapshot()
	week, err := s.MealWeek(day)
	if err != nil || week.Remaining["bread"] != 500 || week.Kcal != 120 || len(s.Purchases) != 1 || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal("meal", err)
	}
	if v, err := restored.SaveDay(photo); err != nil || v != 1 {
		t.Fatal("photo replay", err)
	}
	read := func(book *consult.Book) *httptest.ResponseRecorder {
		h := consult.App(func(*http.Request, bool) (*consult.Book, error) { return book, nil }, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/day?photo="+key, nil))
		return w
	}
	foreign := openBook(t, NewLedger(pool, other), &seed)
	if w := read(foreign); w.Code != 404 || bytes.Contains(w.Body.Bytes(), original) {
		t.Fatal("foreign")
	}
	if _, err = foreign.ReviewFacts(in); !errors.Is(err, consult.ErrCandidate) {
		t.Fatal("foreign link")
	}
	if w := read(restored); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), original) {
		t.Fatal("read photo")
	}
	if _, err = foreign.SaveDay(consult.DayChange{OperationID: "other", Date: day, Photo: fakePhoto(t, 13)}); err != nil {
		t.Fatal(err)
	}
	if w := read(b); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), original) {
		t.Fatal("owner revision")
	}
	run(t, c, "UPDATE record_photos SET original=$1 WHERE owner_id=$2", fakePhoto(t, 11), owner)
	if w := read(restored); w.Code != 503 || w.Body.Len() != 0 {
		t.Fatal("replaced live", w.Code)
	}
	if _, err = consult.OpenStoredBook(ctx, store, nil); !errors.Is(err, consult.ErrRecovery) {
		t.Fatal("replaced", err)
	}
	run(t, c, "DELETE FROM record_photos WHERE owner_id=$1", owner)
	if w := read(b); w.Code != 503 || w.Body.Len() != 0 {
		t.Fatal("missing live", w.Code)
	}
	if _, err = consult.OpenStoredBook(ctx, store, nil); !errors.Is(err, consult.ErrRecovery) {
		t.Fatal("missing", err)
	}
}
