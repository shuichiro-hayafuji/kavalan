//go:build postgreschecks

package postgres

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

// JSONBの区切りに付く空白だけで上限をまたぐ記録を実際のDBで読み返す。
func TestQueueJSONBWhitespace(t *testing.T) {
	ctx := t.Context()
	c := database(t, "queue_size")
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	store := NewLedger(testPool(t, "queue_size"), owner)
	seed := sampleBook()
	openBook(t, store, &seed)
	q, _, _ := msgraph.NewDemo()
	b := msgraph.Batch{Key: "batch-0000000000", Kind: msgraph.Task, TargetID: "tasks"}
	for i := 0; i < 100; i++ {
		b.Entries = append(b.Entries, msgraph.Entry{OperationID: fmt.Sprintf("task-0000000000-%03d", i), Title: strings.Repeat("架 空 ", 48)})
	}
	if err := q.Confirm(b); err != nil {
		t.Fatal(err)
	}
	raw, err := q.ExportJournal()
	if err != nil {
		t.Fatal(err)
	}
	var j map[string]json.RawMessage
	if err := json.Unmarshal(raw, &j); err != nil {
		t.Fatal(err)
	}
	// 1組ずつ確定すると毎回全件を直列化するため、同じ形でIDを分けてまとめる。
	group := bytes.TrimSuffix(bytes.TrimPrefix(j["Batches"], []byte("{")), []byte("}"))
	const limit = 16 << 20
	count := (limit-len(raw))/(len(group)+1) + 1
	var batches bytes.Buffer
	batches.WriteByte('{')
	for i := 0; i < count; i++ {
		if i > 0 {
			batches.WriteByte(',')
		}
		batches.Write(bytes.ReplaceAll(group, []byte("-0000000000"), []byte(fmt.Sprintf("-%010d", i))))
	}
	batches.WriteByte('}')
	j["Batches"] = batches.Bytes()
	data, err := json.Marshal(j)
	if err != nil || len(data) > limit {
		t.Fatal(err, len(data))
	}
	if ok, err := store.WriteQueue(ctx, 0, data); err != nil || !ok {
		t.Fatal(err)
	}
	_, stored, err := store.ReadQueue(ctx)
	if err != nil || len(stored) <= limit {
		t.Fatal(err, len(stored))
	}
	t.Logf("compact=%d jsonb=%d", len(data), len(stored))
	reopened, err := msgraph.OpenStoredQueue(store)
	if err != nil {
		t.Fatal(err)
	}
	round, err := reopened.ExportJournal()
	if err != nil || bytes.Count(round, []byte(b.Entries[0].Title)) != count*100 {
		t.Fatal("title", err)
	}
	restored, err := msgraph.PrepareRestoredQueue(stored)
	if err != nil || bytes.Count(restored, []byte(`"Outcome":"unknown"`)) != count*100 {
		t.Fatal("restore", err)
	}
	// 文字列内の空白で上限を超えた場合は、空白を削って通してはいけない。
	over := bytes.ReplaceAll(data, []byte(b.Entries[0].Title), []byte(b.Entries[0].Title+"        "))
	if !json.Valid(over) || len(over) <= limit {
		t.Fatal("fixture")
	}
	if _, err := msgraph.PrepareRestoredQueue(over); err != msgraph.ErrJournal {
		t.Fatal("size", err)
	}
}
