//go:build postgreschecks

package postgres

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func testPool(t *testing.T, schema string) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig("host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func sampleBook() consult.Snapshot {
	amount := int64(-20)
	return consult.Snapshot{Version: "fixture", AsOf: "2032-02-01T09:00:00+09:00", BalanceSource: "sample", Opening: 100, Anchor: 1, Start: "2032-02-01", End: "2032-02-29",
		Facts:   []consult.Fact{{ID: "payment", Category: "請求", Date: "2032-02-20", Yen: &amount, Confidence: "estimated"}},
		Budgets: []consult.Budget{{ID: "f", Category: "food", Start: "2032-02-01", End: "2032-02-29", Mode: "daily", Limit: 50}}}
}

func openBook(t *testing.T, store *Ledger, seed *consult.Snapshot) *consult.Book {
	t.Helper()
	b, err := consult.OpenStoredBook(t.Context(), store, seed)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLedgerRestart(t *testing.T) {
	c := database(t, "ledger")
	ctx := t.Context()
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, "ledger")
	store := NewLedger(pool, owner)
	seed := sampleBook()
	b := openBook(t, store, &seed)
	buy := consult.Purchase{ID: "item", BudgetID: "f", Use: "2032-02-14", Label: "パン", Method: "card", PaymentID: "payment", Amount: 11}
	review, err := b.ReviewFacts(consult.Intake{Version: seed.Version, Purchase: &consult.PurchaseChange{Purchase: buy}})
	if err != nil || review.ID == "" {
		t.Fatal(err)
	}
	cmd := consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "purchase"}
	saved, err := b.Import(cmd)
	if err != nil {
		t.Fatal(err)
	}
	bill := consult.Bill{Card: "A", Payment: "2032-02-15", Amount: 25, Confirmed: true}
	schedule, err := b.ReviewSchedule(consult.ScheduleInput{Version: saved.Version, Bills: []consult.Bill{bill}})
	if err != nil || schedule.ID == "" {
		t.Fatal(err)
	}
	registered, err := b.Import(consult.ConfirmImport{ID: schedule.ID, Version: saved.Version, OperationID: "bill"})
	if err != nil {
		t.Fatal(err)
	}
	debit := int64(-25)
	row := consult.Candidate{Fact: consult.Fact{ID: "csv/test", Category: "銀行", Date: bill.Payment, Yen: &debit, Confidence: "confirmed"}, Select: true, Evidence: consult.Evidence{Source: "sample"}}
	in := consult.Intake{Version: registered.Version, Rows: []consult.Candidate{row}}
	pair, err := b.ReviewFacts(in)
	if err != nil || len(pair.Pairs) != 1 || pair.ID != "" {
		t.Fatal(err)
	}
	in.Decisions = []consult.Decision{{CSV: row.Fact.ID, Scheduled: pair.Pairs[0].Scheduled.ID, Choice: "same"}}
	matched, err := b.ReviewFacts(in)
	if err != nil || matched.ID == "" {
		t.Fatal(err)
	}
	if _, err = b.Import(consult.ConfirmImport{ID: matched.ID, Version: in.Version, OperationID: "match"}); err != nil {
		t.Fatal(err)
	}
	before := b.Snapshot()
	want, err := before.Cashflow()
	if err != nil || want.Required.Days[28].Closing != 55 {
		t.Fatal("double count", err)
	}
	pool.Close()
	pool = testPool(t, "ledger")
	if _, err = consult.OpenStoredBook(ctx, NewLedger(pool, other), nil); !errors.Is(err, consult.ErrRecovery) {
		t.Fatal("owner", err)
	}
	restored := openBook(t, NewLedger(pool, owner), nil)
	after := restored.Snapshot()
	got, err := after.Cashflow()
	if err != nil || !reflect.DeepEqual(before, after) || !reflect.DeepEqual(want, got) {
		t.Fatal("restored state", err)
	}
	replay, err := restored.Import(cmd)
	if err != nil || !reflect.DeepEqual(replay, saved) || scalar(t, c, "SELECT count(*)::text FROM records") != "4" {
		t.Fatal("replay", err)
	}
}

func stageBalance(t *testing.T, b *consult.Book, value int64, op string) consult.ConfirmImport {
	t.Helper()
	s := b.Snapshot()
	r, err := b.ReviewFacts(consult.Intake{Version: s.Version, Balance: &consult.Balance{AsOf: s.AsOf, Yen: &value, Source: s.BalanceSource}})
	if err != nil || r.ID == "" {
		t.Fatal(err)
	}
	return consult.ConfirmImport{ID: r.ID, Version: r.Version, OperationID: op}
}

func TestLedgerRaceAndRollback(t *testing.T) {
	ctx := t.Context()
	c := database(t, "ledger_race")
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	store := NewLedger(testPool(t, "ledger_race"), owner)
	seed := sampleBook()
	a, b := openBook(t, store, &seed), openBook(t, store, nil)
	left, right := stageBalance(t, a, 101, "left"), stageBalance(t, b, 102, "right")
	errs := make(chan error, 2)
	go func() { _, err := a.Import(left); errs <- err }()
	go func() { _, err := b.Import(right); errs <- err }()
	x, y := <-errs, <-errs
	if x == nil {
		x, y = y, x
	}
	if !errors.Is(x, consult.ErrStale) || y != nil {
		t.Fatal(x, y)
	}
	restored := openBook(t, store, nil)
	old := restored.Snapshot()
	if old.Opening != 101 && old.Opening != 102 {
		t.Fatal("lost edit")
	}
	next := stageBalance(t, restored, 103, "next")
	run(t, c, `ALTER TABLE records ADD CONSTRAINT simulated_failure CHECK(revision<3)`)
	if _, err := restored.Import(next); err == nil {
		t.Fatal("expected failure")
	}
	if !reflect.DeepEqual(old, restored.Snapshot()) || !reflect.DeepEqual(old, openBook(t, store, nil).Snapshot()) {
		t.Fatal("partial update")
	}
	run(t, c, "ALTER TABLE records DROP CONSTRAINT simulated_failure")
	if _, err := restored.Import(next); err != nil {
		t.Fatal(err)
	}
	if openBook(t, store, nil).Snapshot().Opening != 103 {
		t.Fatal("missing retry")
	}
	bad := NewLedger(testPool(t, "ledger_race"), other)
	if _, err := bad.Append(ctx, 1, "", []byte("[]"), nil); err == nil || scalar(t, c, "SELECT count(*)::text FROM owners") != "1" {
		t.Fatal("partial owner", err)
	}
}
