//go:build ownerchecks && postgreschecks

package postgres

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

// 専用の使い捨てDBに限り、APIと同じ権限で架空の台帳を開く。
func drillStore(t *testing.T) (*Ledger, *pgxpool.Pool) {
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=kavalan dbname=kavalan sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	subject := identity.Owner{Subject: "only-fixture", Host: "owner.example.invalid", WebClient: "123-web.apps.googleusercontent.com", IOSClient: "123-ios.apps.googleusercontent.com"}
	id, err := subject.LedgerID()
	if err != nil {
		t.Fatal(err)
	}
	return NewLedger(pool, id), pool
}

func TestSeedOwner(t *testing.T) {
	store, pool := drillStore(t)
	var empty bool
	if err := pool.QueryRow(t.Context(), "SELECT NOT EXISTS(SELECT 1 FROM owners)").Scan(&empty); err != nil || !empty {
		t.Fatal("expected empty fixture DB")
	}
	seed := sampleBook()
	b := openBook(t, store, &seed)
	if _, err := b.SaveDay(consult.DayChange{OperationID: "fixture-photo", Date: "2032-02-14", Photo: fakePhoto(t, 10)}); err != nil {
		t.Fatal(err)
	}
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	ask(t, b, id, 0, "2月28日まで、2月23日に旅行費30円なら", 200, nil)
}

func TestReadOwner(t *testing.T) {
	store, pool := drillStore(t)
	b := openBook(t, store, nil)
	s := b.Snapshot()
	if s.Version != sampleBook().Version || s.Opening != sampleBook().Opening || len(s.Facts) != 1 {
		t.Fatal("ledger")
	}
	day, err := b.Day("2032-02-14")
	if err != nil || len(day.Photos) != 1 || day.Photos[0].ID != fmt.Sprintf("%x", sha256.Sum256(fakePhoto(t, 10))) {
		t.Fatal("photo")
	}
	var id string
	if err := pool.QueryRow(t.Context(), "SELECT thread_id FROM consultations WHERE turn=1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	r := ask(t, b, id, 1, "20円なら", 200, nil)
	if r.Revision != 2 || len(r.ExpensePlans) != 2 || r.ExpensePlans[1].Amount != 20 {
		t.Fatal("discussion")
	}
}

func TestNextOwnerPhoto(t *testing.T) {
	store, _ := drillStore(t)
	b := openBook(t, store, nil)
	if n, e := b.SaveDay(consult.DayChange{OperationID: "fixture-next", Date: "2032-02-14", Revision: 1, Photo: fakePhoto(t, 11)}); e != nil || n != 2 {
		t.Fatal(n, e)
	}
}
