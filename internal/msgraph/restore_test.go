//go:build darwin || linux

package msgraph

import (
	"encoding/json"
	"testing"
	"time"
)

// 退避後に外部だけで登録が完了した状態を再現する。
func TestRestoreAfterExternalWrite(t *testing.T) {
	for _, kind := range []Kind{Event, Task} {
		t.Run(string(kind), func(t *testing.T) {
			q, b := fixture(t, kind)
			b.Remove = nil
			if err := q.Confirm(b); err != nil {
				t.Fatal(err)
			}
			snapshot, err := q.ExportJournal()
			if err != nil {
				t.Fatal(err)
			}
			path := target(kind).path()
			data := result(b.Entries[0], kind)
			get := calendarOK
			if kind == Task {
				get = listOK
			}
			verify := step{"GET", path + "/external", 200, data}
			if resume(t, q, b, get, step{"POST", path, 201, data}, verify).Writes[0].Outcome != Confirmed {
				t.Fatal("original")
			}
			snapshot, err = PrepareRestoredQueue(snapshot)
			if err != nil || snapshot == nil {
				t.Fatal("restore", err)
			}
			if update, err := PrepareRestoredQueue(snapshot); err != nil || update != nil {
				t.Fatal("not idempotent")
			}
			restored := &Queue{now: time.Now, demo: &memoryJournal{data: snapshot}}
			// 検索にまだ反映されていなくてもPOSTは許さない。
			pending := resume(t, restored, b, step{"GET", path, 200, `{"value":[]}`})
			if pending.Writes[0].Outcome != Unknown {
				t.Fatal(pending)
			}
			done := resume(t, restored, b, step{"GET", path, 200, `{"value":[` + data + `]}`}, verify)
			if done.Writes[0].Outcome != Confirmed || resume(t, restored, b).Writes[0].Outcome != Confirmed {
				t.Fatal(done)
			}
		})
	}
}

func TestRestoreQueueStates(t *testing.T) {
	_, b := fixture(t, Task)
	for _, state := range []State{Failed, Unchecked, Confirmed, Skipped, Unknown} {
		p := progress{Outcome: state, Detail: state}
		if state == Confirmed || state == Unknown {
			p.ID = "known"
		}
		j := journal{Version: 1, Batches: map[string]*record{b.Key: {Plan: b, Writes: []progress{p}}}}
		raw, err := json.Marshal(j)
		if err != nil {
			t.Fatal(err)
		}
		data, err := PrepareRestoredQueue(raw)
		if err != nil {
			t.Fatal(err)
		}
		if state != Failed && state != Unchecked {
			if data != nil {
				t.Fatal("既存の照合結果が変わりました", state)
			}
			continue
		}
		var got journal
		if json.Unmarshal(data, &got) != nil || got.Batches[b.Key].Writes[0] != (progress{Outcome: Unknown, Detail: Unknown}) {
			t.Fatal(state)
		}
		extra := append([]byte(`{"future":true,`), raw[1:]...)
		if data, err := PrepareRestoredQueue(extra); err != ErrJournal || data != nil {
			t.Fatal("未知の項目を上書き")
		}
	}
}
