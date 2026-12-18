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
	cash, err := s.Cashflow()
	if err != nil || len(cash.Required.Days) != 29 {
		t.Fatal(err)
	}
	for _, d := range cash.Required.Days {
		want := int64(100)
		if d.Date >= "2032-02-20" {
			want -= 20
		}
		if d.Closing != want {
			t.Fatal(d.Date, d.Closing, want)
		}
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

func TestWriteAfterOfflineRestore(t *testing.T) {
	store, _ := drillStore(t)
	b := openBook(t, store, nil)
	change := consult.DayChange{OperationID: "offline-weight", Date: "2032-02-14", Revision: 2, Grams: 64000}
	if n, err := b.SaveDay(change); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	fresh, _ := drillStore(t)
	reopened := openBook(t, fresh, nil)
	day, err := reopened.Day(change.Date)
	if err != nil || day.Grams != change.Grams || day.Revision != 3 || len(day.Photos) != 2 {
		t.Fatal("offline readback", err)
	}
}

func TestNextOwnerPhoto(t *testing.T) {
	store, _ := drillStore(t)
	b := openBook(t, store, nil)
	if n, e := b.SaveDay(consult.DayChange{OperationID: "fixture-next", Date: "2032-02-14", Revision: 1, Photo: fakePhoto(t, 11)}); e != nil || n != 2 {
		t.Fatal(n, e)
	}
}

// 二つ目の復元点には追加と訂正を含める。最初の復元点にはどちらもない。
func TestOwnerRegistration(t *testing.T) {
	store, _ := drillStore(t)
	b := openBook(t, store, nil)
	for _, step := range []struct {
		key, date string
		amount    int64
	}{{"fixture-add", "2032-02-18", 30}, {"fixture-change", "2032-02-19", 25}} {
		row := consult.Candidate{Select: true, Fact: consult.Fact{ID: "manual/fixture", Category: "報酬", Date: step.date, Yen: &step.amount, Confidence: "estimated"}, Evidence: consult.Evidence{Source: "fixture"}}
		r, err := b.ReviewFacts(consult.Intake{Version: b.Snapshot().Version, Rows: []consult.Candidate{row}})
		if err != nil || r.ID == "" {
			t.Fatal(step.key, err)
		}
		saved, err := b.Import(consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: step.key})
		if err != nil || saved.Count != 1 {
			t.Fatal(step.key, err)
		}
	}
}

func TestReadCorrectedOwner(t *testing.T) {
	store, pool := drillStore(t)
	b := openBook(t, store, nil)
	s := b.Snapshot()
	// Cashflowには日割り予算も含まれる。入出金の件数は台帳で照合する。
	if len(s.Facts) != 2 {
		t.Fatal("restored facts", len(s.Facts))
	}
	var matched int
	for _, f := range s.Facts {
		if f.ID == "manual/fixture" && f.Category == "報酬" && f.Date == "2032-02-19" && f.Yen != nil && *f.Yen == 25 {
			matched++
		}
	}
	if matched != 1 {
		t.Fatal("corrected payment", matched)
	}
	cash, err := s.Cashflow()
	if err != nil || len(cash.Required.Days) != 29 {
		t.Fatal("restored entries", err)
	}
	for _, d := range cash.Required.Days {
		want := int64(100)
		if d.Date >= "2032-02-19" {
			want += 25
		}
		if d.Date >= "2032-02-20" {
			want -= 20
		}
		if d.Closing != want {
			t.Fatal(d.Date, d.Closing, want)
		}
	}
	day, e := b.Day("2032-02-14")
	if e != nil || len(day.Photos) != 2 {
		t.Fatal("restored photos", e)
	}
	for i, photo := range day.Photos {
		if photo.ID != fmt.Sprintf("%x", sha256.Sum256(fakePhoto(t, 10+i))) {
			t.Fatal("photo digest", i)
		}
	}
	base, err := sampleBook().Cashflow()
	if err != nil || len(base.Planned.Days) != 29 {
		t.Fatal(err)
	}
	for i, key := range []string{"fixture-add", "fixture-change"} {
		var op consult.ConfirmImport
		if err := pool.QueryRow(t.Context(), "SELECT payload->'Import' FROM records WHERE operation_id=$1", key).Scan(&op); err != nil || op.OperationID != key {
			t.Fatal(key, err)
		}
		result, err := b.Import(op)
		if err != nil || result.Count != 1 || len(result.Current.Forecast.Days) != 29 {
			t.Fatal(key, err)
		}
		want := base.Planned.Days[17].Closing + []int64{30, 0}[i]
		if result.Current.Forecast.Days[17].Closing != want {
			t.Fatal(key, "replayed amount")
		}
	}
	var count int
	if e := pool.QueryRow(t.Context(), "SELECT count(*) FROM records").Scan(&count); e != nil || count != 5 || b.Snapshot().Version != cash.Version {
		t.Fatal("duplicate", e, count)
	}
}
