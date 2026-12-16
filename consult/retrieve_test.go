package consult

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRetrieveAnswer(t *testing.T) {
	b, e := NewBook(fixture())
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	other, _ := b.StartThread()
	calls := 0
	const token = "test-request-0000000000001"
	h := App(func(*http.Request, bool) (*Book, error) { return b, nil }, func(ctx context.Context, turn Turn) (string, error) {
		calls++
		raw, _ := json.Marshal(turn)
		if strings.Contains(string(raw), token) {
			t.Fatal("照合IDをモデルに渡した")
		}
		ReportChatRoute(ctx, "chatgpt")
		return twoOptions(ctx, turn)
	})
	w := request(h, "consult/chat", `{"Question":"提案","ThreadID":"`+id+`","RequestID":"`+token+`"}`)
	if w.Code != 200 || calls != 3 {
		t.Fatal(w.Code, calls)
	}
	var reply Reply
	if json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.FactWindows) != 1 || reply.FactWindows[0].End != fixture().End ||
		len(reply.FactWindows[0].Periods) != 2 || reply.FactWindows[0].Periods[1].Missing != "入出金ともに0件" {
		t.Fatal("復元対象の回答に試算前の登録状況がありません")
	}
	q := replyLookup{ThreadID: id, RequestID: token, Version: "v1", Revision: 1}
	check := func(key replyLookup, status int) {
		raw, _ := json.Marshal(key)
		result := request(h, "consult/reply", string(raw))
		if result.Code != status || result.Header().Get("Cache-Control") != "no-store" || calls != 3 {
			t.Fatal(result.Code, status, calls)
		}
		if status == 200 && result.Body.String() != w.Body.String() {
			t.Fatal("元の回答と不一致")
		}
		if status != 200 && result.Body.Len() != 0 {
			t.Fatal("無効な照会で本文が返った")
		}
	}
	check(q, 200)
	check(q, 200)
	wrong := q
	wrong.RequestID += "a"
	check(wrong, 404)
	wrong = q
	wrong.ThreadID = other
	check(wrong, 404)
	wrong = q
	wrong.Revision++
	check(wrong, 404)
	wrong = q
	wrong.Version = "old"
	check(wrong, 409)
	wrong = q
	wrong.RequestID = ""
	check(wrong, 400)
	if w := request(h, "consult/reply", `{"Question":"質問"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if !reflect.DeepEqual(b.Snapshot(), fixture()) {
		t.Fatal("照会で家計が変化")
	}
	th, _ := b.thread(id)
	if _, e := b.Adopt(Choice{id, "v1", "confirm", 1, 2}); e != nil {
		t.Fatal(e)
	}
	check(q, 409)
	if th.recent != nil || !th.retired {
		t.Fatal("更新前の回答が残った")
	}
}

func TestRetrieveExpiry(t *testing.T) {
	s := fixture()
	var th Thread
	h := WithThreads(func(*http.Request) (Snapshot, error) { return s, nil }, twoOptions, func(*http.Request, string) (*Thread, error) { return &th, nil })
	const key = `{"ThreadID":"test","RequestID":"000000000000000000000","Version":"v1","Revision":1}`
	const ask = `{"ThreadID":"test","Question":"候補","RequestID":"000000000000000000000"}`
	if w := request(h, "consult/chat", ask); w.Code != 200 {
		t.Fatal(w.Code)
	}
	th.mu.Lock()
	th.recent.expires = time.Now().Add(-time.Second)
	th.mu.Unlock()
	if w := request(h, "consult/reply", key); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := request(h, "consult/chat", `{"ThreadID":"test","Question":"再検討","Revision":1}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if th.recent != nil {
		t.Fatal("前の回答が残った")
	}
	if w := request(h, "consult/reply", key); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
