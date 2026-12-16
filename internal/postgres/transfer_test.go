//go:build postgreschecks && (darwin || linux)

package postgres_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
	"github.com/shuichiro-hayafuji/kavalan/internal/transfer"
)

func TestLegacyTransfer(t *testing.T) {
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable search_path=legacy_transfer")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	run := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	run("CREATE SCHEMA legacy_transfer")
	c, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = postgres.Migrate(ctx, c.Conn())
	c.Release()
	if err != nil {
		t.Fatal(err)
	}
	dir := func() string {
		d := t.TempDir()
		if err := os.Chmod(d, 0700); err != nil {
			t.Fatal(err)
		}
		return d
	}
	src := transfer.Source{Primary: dir(), Backup: dir(), Witness: dir(), Queue: filepath.Join(dir(), "queue")}
	q, err := msgraph.InitQueue(src.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.SavePreferences(dayplan.Preferences{Rules: []dayplan.Preference{{Title: "散歩", Mode: dayplan.Low, Start: "2032-02-01"}}}); err != nil {
		t.Fatal(err)
	}
	task := msgraph.Batch{Key: "legacy-task-00001", Kind: msgraph.Task, TargetID: "tasks", Entries: []msgraph.Entry{{OperationID: "legacy-task-00002", Title: "テスト"}}}
	if err = q.Confirm(task); err != nil {
		t.Fatal(err)
	}
	_, client, _ := msgraph.NewDemo()
	if result, err := q.Resume(ctx, client, task.Key); err != nil || result.Writes[0].Outcome != msgraph.Confirmed {
		t.Fatal(err)
	}
	seed := consult.Snapshot{Version: "seed", Anchor: 1, Opening: 100, Start: "2032-02-01", End: "2032-02-29", DefaultPolicies: map[string]string{"food": "優先"}, Budgets: []consult.Budget{{ID: "f", Category: "food", Start: "2032-02-01", End: "2032-02-29", Mode: "daily", Limit: 30}}}
	b, err := consult.OpenWitnessedBook(src.Primary, src.Backup, src.Witness, seed)
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	photoID := fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
	day := seed.Start
	for _, d := range []consult.DayChange{{Date: day, OperationID: "photo", Photo: data.Bytes()}, {Date: day, OperationID: "weight", Revision: 1, Grams: 54000}} {
		if _, err = b.SaveDay(d); err != nil {
			t.Fatal(err)
		}
	}
	p := consult.Purchase{ID: "item", BudgetID: "f", Use: day, Label: "食事", Method: "card", PaymentID: "purchase/item", Amount: 10}
	lot := consult.Lot{ID: "food", Bought: day, PhotoID: photoID, PurchaseID: p.ID, Items: []consult.Food{{ID: "a", Name: "パン", Unit: "個", Units: 1000}}}
	r, err := b.ReviewFacts(consult.Intake{Version: seed.Version, Purchase: &consult.PurchaseChange{Purchase: p, PaymentDate: "2032-02-10"}, Food: &consult.FoodChange{Lot: &lot, Meals: []consult.Meal{{ID: "m", Date: day, Slot: "朝", Units: 500, ItemID: "a"}}}})
	if err != nil || r.ID == "" {
		t.Fatal("stage", err)
	}
	cmd := consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: "buy"}
	receipt, err := b.Import(cmd)
	if err != nil {
		t.Fatal(err)
	}
	before, err := consult.LocalCheckpoint(src.Primary, src.Backup)
	if err != nil {
		t.Fatal(err)
	}
	to := postgres.NewLedger(pool, "00000000-0000-4000-8000-000000000001")
	count := func(table string) int {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	run("ALTER TABLE owners ADD CONSTRAINT reject_queue CHECK(queue_revision=0)")
	if _, err = transfer.Copy(ctx, src, to); err == nil || count("owners")+count("records")+count("record_photos") != 0 {
		t.Fatal("partial transfer", err)
	}
	run("ALTER TABLE owners DROP CONSTRAINT reject_queue")
	for range 2 {
		point, err := transfer.Copy(ctx, src, to)
		if err != nil || point.ContentSHA256 != before.ContentSHA256 || point.Records != 4 || point.Photos != 1 || point.Weights != 1 || point.Meals != 1 || point.Purchases != 1 || count("records") != 4 || count("record_photos") != 1 {
			t.Fatal("copy", err)
		}
	}
	rebuilt, err := consult.OpenStoredBook(ctx, to, nil)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := rebuilt.Import(cmd); err != nil || !reflect.DeepEqual(saved, receipt) {
		t.Fatal("receipt", err)
	}
	migrated, err := msgraph.OpenStoredQueue(to)
	if err != nil {
		t.Fatal(err)
	}
	if reports, err := migrated.Reports(); err != nil || reports[task.Key].Writes[0].Outcome != msgraph.Confirmed {
		t.Fatal("queue", err)
	}
	run("UPDATE records SET payload=jsonb_set(payload,'{State,Opening}','999') WHERE revision=1")
	if _, err = transfer.Copy(ctx, src, to); !errors.Is(err, postgres.ErrMismatch) {
		t.Fatal("destination changed", err)
	}
	after, err := consult.LocalCheckpoint(src.Primary, src.Backup)
	if err != nil || before != after {
		t.Fatal("source changed", err)
	}
	resumed, err := consult.ResumeLocalBook(src.Primary, src.Backup, src.Witness)
	if err != nil || !reflect.DeepEqual(resumed.Snapshot(), b.Snapshot()) {
		t.Fatal("rollback", err)
	}
}
