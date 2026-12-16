//go:build postgreschecks

package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

func ask(t *testing.T, b *consult.Book, id string, revision int, question string, want int, next consult.Next) consult.Reply {
	t.Helper()
	if next == nil {
		next = func(context.Context, consult.Turn) (string, error) {
			t.Fatal("unexpected model call")
			return "", consult.ErrStep
		}
	}
	h := consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, next)
	body, _ := json.Marshal(map[string]any{"ThreadID": id, "Revision": revision, "Question": question})
	req := httptest.NewRequest("POST", "/v1/consult/chat", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var r consult.Reply
	if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &r) != nil {
		t.Fatalf("want %d got %d", want, w.Code)
	}
	return r
}

type interruptedQueue struct {
	*Ledger
	saves int
}

func (q *interruptedQueue) WriteQueue(ctx context.Context, rev int64, data []byte) (bool, error) {
	q.saves++
	if q.saves == 3 {
		return false, errors.New("interrupted after send")
	}
	return q.Ledger.WriteQueue(ctx, rev, data)
}

func TestSessionAndPendingOperation(t *testing.T) {
	c := database(t, "session_check")
	ctx := t.Context()
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, "session_check")
	store := NewLedger(pool, owner)
	seed := sampleBook()
	seed.DefaultPolicies = map[string]string{"food": "優先"}
	b := openBook(t, store, &seed)
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	fake := func(context.Context, consult.Turn) (string, error) { return `{"Answer":"今回の希望"}`, nil }
	ask(t, b, id, 0, "一時の条件", 200, fake)
	foreign := openBook(t, NewLedger(pool, other), &seed)
	ask(t, foreign, id, 1, "続き", 404, fake)
	q, err := msgraph.OpenStoredQueue(&interruptedQueue{Ledger: store})
	if err != nil {
		t.Fatal(err)
	}
	_, client, _ := msgraph.NewDemo()
	batch := msgraph.Batch{Key: "sample-task-00001", Kind: msgraph.Task, TargetID: "tasks", Entries: []msgraph.Entry{{OperationID: "sample-task-00002", Title: "確認"}}}
	if err = q.Confirm(batch); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Resume(ctx, client, batch.Key); !errors.Is(err, msgraph.ErrJournal) || len(client.DemoTasks()) != 1 {
		t.Fatal("interrupt", err)
	}
	pool.Close()
	pool = testPool(t, "session_check")
	store = NewLedger(pool, owner)
	reopened := openBook(t, store, nil)
	check := func(_ context.Context, in consult.Turn) (string, error) {
		if len(in.Previous) != 1 || !strings.Contains(in.Previous[0], "今回の希望") {
			t.Fatal("lost history")
		}
		return fake(ctx, in)
	}
	ask(t, reopened, id, 1, "続き", 200, check)
	ask(t, reopened, id, 2, "別の相談。確認", 200, func(_ context.Context, in consult.Turn) (string, error) {
		if len(in.Previous) != 0 {
			t.Fatal("past consultation")
		}
		return fake(ctx, in)
	})
	if strings.Contains(scalar(t, c, "SELECT context_data::text FROM consultations"), "一時の条件") {
		t.Fatal("old topic")
	}
	run(t, c, "UPDATE consultations SET expires_at=now()-interval '1 second'")
	expired := openBook(t, store, nil)
	ask(t, expired, id, 3, "続き", 404, fake)
	if expired.Snapshot().DefaultPolicies["food"] != "優先" {
		t.Fatal("policy lost")
	}
	retry, err := msgraph.OpenStoredQueue(store)
	if err != nil {
		t.Fatal(err)
	}
	reports, err := retry.Reports()
	if err != nil || reports[batch.Key].Writes[0].Outcome != msgraph.Unknown {
		t.Fatal("lost status", err)
	}
	done, err := retry.Resume(ctx, client, batch.Key)
	if err != nil || done.Writes[0].Outcome != msgraph.Confirmed || len(client.DemoTasks()) != 1 {
		t.Fatal("reconcile", done, err)
	}
}

func TestSessionDeadline(t *testing.T) {
	c := database(t, "deadline_check")
	if err := Migrate(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	store := NewLedger(testPool(t, "deadline_check"), owner)
	seed := sampleBook()
	b := openBook(t, store, &seed)
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	ask(t, b, id, 0, "2月24日まで、2月15日に旅行費5万円なら？", 200, nil)
	r := ask(t, openBook(t, store, nil), id, 1, "3万円なら？", 200, nil)
	if !strings.Contains(r.Text, "2032-02-24") || !strings.Contains(r.Text, "2032-02-15") {
		t.Fatal("deadline")
	}
	ask(t, b, id, 1, "2万円なら？", 409, nil)
}

func TestRecentSessions(t *testing.T) {
	ctx := t.Context()
	c := database(t, "recent_check")
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, "recent_check")
	store := NewLedger(pool, owner)
	seed := sampleBook()
	b := openBook(t, store, &seed)
	id, err := b.StartThread()
	if err != nil {
		t.Fatal(err)
	}
	ask(t, b, id, 0, "2月24日まで、2月15日に旅行費5万円なら？", 200, nil)
	cards, err := store.RecentSessions(ctx, seed.Version)
	if err != nil || len(cards) != 1 || cards[0].Title != "一度だけの支出" || cards[0].ThreadID != id || cards[0].Revision != 1 || cards[0].Version != seed.Version {
		t.Fatal("metadata", err)
	}
	for _, inv := range []*Ledger{store, NewLedger(pool, "00000000-0000-0000-0000-000000000012")} {
		version := seed.Version
		if inv == store {
			version = "changed"
		}
		if got, err := inv.RecentSessions(ctx, version); err != nil || len(got) != 0 {
			t.Fatal("scope", err)
		}
	}
	run(t, c, "UPDATE consultations SET expires_at=now()-interval '1 second'")
	if got, err := store.RecentSessions(ctx, seed.Version); err != nil || len(got) != 0 {
		t.Fatal("expired", err)
	}
}

func TestWeekQueueCheckBothVersions(t *testing.T) {
	c := database(t, "weekly_revision")
	ctx := t.Context()
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, "weekly_revision")
	store := NewLedger(pool, owner)
	seed := sampleBook()
	b := openBook(t, store, &seed)
	data := []byte(`{"Version":1,"Batches":{}}`)
	cmd := stageBalance(t, b, 12, "new-balance")
	if _, e := b.Import(cmd); e != nil {
		t.Fatal(e)
	}
	if ok, e := store.WriteQueueAtBook(ctx, 0, data, seed.Version); e != nil || ok {
		t.Fatal("stale household", ok, e)
	}
	v := b.Snapshot().Version
	if ok, e := store.WriteQueueAtBook(ctx, 0, data, v); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if ok, e := store.WriteQueueAtBook(ctx, 0, data, v); e != nil || ok {
		t.Fatal("stale queue", ok, e)
	}
	if n, _, e := store.ReadQueue(ctx); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}
