//go:build postgreschecks

package postgres

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestAdoptOnlyCurrentAnswer(t *testing.T) {
	const schema = "adopt_session"
	ctx := t.Context()
	c := database(t, schema)
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	seed := sampleBook()
	first := NewLedger(testPool(t, schema), owner)
	second := NewLedger(testPool(t, schema), owner)
	web := openBook(t, first, &seed)
	ios := openBook(t, second, nil)
	propose := func(_ context.Context, turn consult.Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"Preview":{"Version":"fixture","Changes":[{"ID":"f","Limit":36}]}}`, nil
		}
		return `{"Answer":"選択してください"}`, nil
	}
	start := func(op string) consult.Choice {
		t.Helper()
		id, err := web.StartThread()
		if err != nil {
			t.Fatal(err)
		}
		reply := ask(t, web, id, 0, "予算を比較", 200, propose)
		if len(reply.Proposals) != 1 {
			t.Fatal("no proposal")
		}
		return consult.Choice{ThreadID: id, Version: seed.Version, Revision: 1, Number: 1, OperationID: op}
	}
	stale := start("stale")
	ask(t, ios, stale.ThreadID, 1, "別の相談です。新しい試算", 200, propose)
	if _, err := web.Adopt(stale); !errors.Is(err, consult.ErrStale) {
		t.Fatalf("adopted old answer: %v", err)
	}
	expired := start("expired")
	run(t, c, "UPDATE consultations SET expires_at=now()-interval '1 second' WHERE owner_id=$1 AND thread_id=$2", owner, expired.ThreadID)
	if _, err := web.Adopt(expired); !errors.Is(err, consult.ErrStale) {
		t.Fatal("expired", err)
	}
	if web.Snapshot().Version != seed.Version || openBook(t, second, nil).Snapshot().Version != seed.Version {
		t.Fatal("changed")
	}
	valid := start("current")
	saved, err := web.Adopt(valid)
	if err != nil || saved.Version == seed.Version {
		t.Fatal("current", err)
	}
	run(t, c, "DELETE FROM consultations WHERE owner_id=$1", owner)
	restored := openBook(t, second, nil)
	again, err := restored.Adopt(valid)
	if err != nil || again.Version != saved.Version || restored.Snapshot().Budgets[0].Limit != 36 || scalar(t, c, "SELECT count(*)::text FROM records") != "2" {
		t.Fatal("replay", err)
	}
}
func TestTransferPastAdoption(t *testing.T) {
	const schema = "prior_adoption"
	ctx := t.Context()
	c := database(t, schema)
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	dst := NewLedger(testPool(t, schema), owner)
	primary, backup := t.TempDir(), t.TempDir()
	for _, dir := range []string{primary, backup} {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	seed := sampleBook()
	local, err := consult.OpenLocalBook(primary, backup, seed)
	if err != nil {
		t.Fatal(err)
	}
	id, err := local.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	ask(t, local, id, 0, "予算を試算", 200, func(_ context.Context, turn consult.Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"Preview":{"Version":"fixture","Changes":[{"ID":"f","Limit":36}]}}`, nil
		}
		return `{"Answer":"選択してください"}`, nil
	})
	choice := consult.Choice{ThreadID: id, Version: seed.Version, Revision: 1, Number: 1, OperationID: "prior"}
	saved, err := local.Adopt(choice)
	if err != nil {
		t.Fatal(err)
	}
	if err = dst.Transfer(ctx, func(target *TransferTarget) error {
		_, err := consult.TransferLocal(ctx, primary, backup, "", target)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	again, err := openBook(t, dst, nil).Adopt(choice)
	if err != nil || again.Version != saved.Version || scalar(t, c, "SELECT count(*)::text FROM consultations") != "0" {
		t.Fatal("history", err)
	}
}
