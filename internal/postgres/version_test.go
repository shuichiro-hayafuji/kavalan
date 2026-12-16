//go:build postgreschecks

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestSessionBookVersion(t *testing.T) {
	const schema = "session_versions"
	c := database(t, schema)
	ctx := t.Context()
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	first := NewLedger(testPool(t, schema), owner)
	second := NewLedger(testPool(t, schema), owner)
	seed := sampleBook()
	b := openBook(t, first, &seed)
	other := openBook(t, second, nil)
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	ask(t, b, id, 0, "最初の相談", 200, func(context.Context, consult.Turn) (string, error) { return `{"Answer":"test"}`, nil })
	// 片方で推論を待っている間に別の接続で家計を更新する。
	var version string
	ask(t, b, id, 1, "追加の質問", 409, func(context.Context, consult.Turn) (string, error) {
		buy := consult.Purchase{ID: "sample", BudgetID: "f", Use: "2032-02-14", Label: "fixture", Method: "card", PaymentID: "payment", Amount: 11}
		review, err := other.ReviewFacts(consult.Intake{Version: seed.Version, Purchase: &consult.PurchaseChange{Purchase: buy}})
		if err != nil {
			t.Fatal(err)
		}
		result, err := other.Import(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "change"})
		if err != nil {
			t.Fatal(err)
		}
		version = result.Version
		return `{"Answer":"old"}`, nil
	})
	if version == "" || version == seed.Version {
		t.Fatal("book not updated")
	}
	// 古いプロセスに残った会話を推論に渡さない。
	ask(t, b, id, 1, "もう一度", 409, nil)
	if turn, _, _, err := first.LoadSession(ctx, id, seed.Version); err != nil || turn != 0 {
		t.Fatal("old context", turn, err)
	}
	if cards, err := first.RecentSessions(ctx, seed.Version); err != nil || len(cards) != 0 {
		t.Fatal("old list", err)
	}
	for _, tc := range []struct {
		id   string
		turn uint64
	}{{"new", 1}, {id, 2}} {
		if expiry, err := first.SaveSession(ctx, tc.id, seed.Version, tc.turn, []byte("{}")); err != nil || !expiry.IsZero() {
			t.Fatal("stale save", tc, err)
		}
	}
	var turn int
	if err := c.QueryRow(ctx, "SELECT turn FROM consultations WHERE owner_id=$1 AND thread_id=$2", owner, id).Scan(&turn); err != nil || turn != 1 {
		t.Fatal(turn, err)
	}
	restored := openBook(t, first, nil)
	current, err := restored.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	ask(t, restored, current, 0, "更新後の相談", 200, func(context.Context, consult.Turn) (string, error) { return `{"Answer":"current"}`, nil })
	if cards, err := second.RecentSessions(ctx, version); err != nil || len(cards) != 1 || cards[0].ThreadID != current {
		t.Fatal("current", err)
	}
}

// 家計の確定を待つ相談は、待機前の版を使って保存してはいけない。
func TestSessionWaitsForCommit(t *testing.T) {
	const schema = "session_writes"
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c := database(t, schema)
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	seed := sampleBook()
	reader := NewLedger(testPool(t, schema), owner)
	openBook(t, reader, &seed)
	tx, err := c.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	writer := &Ledger{pool: tx, owner: owner}
	if ok, err := writer.Append(ctx, 2, "revision", []byte(`{"State":{"Version":"later"}}`), nil); err != nil || !ok {
		t.Fatal(ok, err)
	}
	type result struct {
		expiry time.Time
		err    error
	}
	done := make(chan result, 1)
	go func() {
		expiry, err := reader.SaveSession(ctx, "pending", seed.Version, 1, []byte("{}"))
		done <- result{expiry, err}
	}()
	for {
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case r := <-done:
			t.Fatal("did not wait", r)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if !r.expiry.IsZero() || r.err != nil {
		t.Fatal("saved old reply", r)
	}
}
