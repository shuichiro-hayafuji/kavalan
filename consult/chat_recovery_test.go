package consult

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func TestChatRecovery(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
		status  int
	}{
		{"timeout", context.DeadlineExceeded, 504},
		{"quota", ErrQuota, 429},
		{"session", ErrUnauthorized, 401},
		{"model", errors.New("private"), 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture()
			book, e := NewBook(s)
			if e != nil {
				t.Fatal(e)
			}
			id, e := book.StartThread()
			if e != nil {
				t.Fatal(e)
			}
			calls := 0
			h := App(func(*http.Request, bool) (*Book, error) { return book, nil }, func(ctx context.Context, turn Turn) (string, error) {
				calls++
				if len(turn.Previous) > 0 {
					t.Fatal("未完了の相談を送信")
				}
				if len(turn.History) == 0 {
					return twoOptions(ctx, turn)
				}
				if len(turn.History) != 1 {
					t.Fatal("自動再送")
				}
				return "", tc.failure
			})
			w := request(h, "consult/chat", `{"ThreadID":"`+id+`","Question":"案を比較"}`)
			if w.Code != tc.status || calls != 2 || w.Body.Len() != 0 {
				t.Fatal(w.Code, calls, w.Body.Len())
			}
			if got := request(h, "confirm", encodeChoice(Choice{id, s.Version, "attempt", 1, 1})); got.Code != 409 {
				t.Fatal("未完了の案を反映", got.Code)
			}
			if !reflect.DeepEqual(s, book.Snapshot()) {
				t.Fatal("予算が変化")
			}
			thread, e := book.thread(id)
			if e != nil || thread.revision != 0 || len(thread.previous) != 0 {
				t.Fatal("未完了の回答を保存", e)
			}
			fresh, e := book.StartThread()
			if e != nil || fresh == id {
				t.Fatal("新しい相談を作成できない", e)
			}
			separate := App(func(*http.Request, bool) (*Book, error) { return book, nil }, func(ctx context.Context, turn Turn) (string, error) {
				if len(turn.Previous) > 0 {
					t.Fatal("古い履歴を送信")
				}
				return twoOptions(ctx, turn)
			})
			w = request(separate, "consult/chat", `{"ThreadID":"`+fresh+`","Question":"条件を補って比較"}`)
			var r Reply
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Revision != 1 || len(r.Proposals) != 2 || !reflect.DeepEqual(s, book.Snapshot()) {
				t.Fatal(w.Code, r.Revision)
			}
		})
	}
}

func TestChatDisplayedVersion(t *testing.T) {
	s := fixture()
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, e := book.StartThread()
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	h := App(func(_ *http.Request, write bool) (*Book, error) {
		if write {
			t.Fatal("相談からの書き込み")
		}
		return book, nil
	}, func(_ context.Context, turn Turn) (string, error) {
		calls++
		if turn.Version != s.Version {
			t.Fatal("利用者の指定で版が変わりました")
		}
		return `{"Answer":"確認済み"}`, nil
	})
	ask := func(v string, rev int, question string) int {
		payload, _ := json.Marshal(map[string]any{"Question": question, "ExpectedVersion": v, "ThreadID": id, "Revision": rev})
		return request(h, "consult/chat", string(payload)).Code
	}
	for i := 0; i < 2; i++ {
		for _, v := range []string{"", s.Version + "-old"} {
			if code := ask(v, i, "予算を確認"); code != 409 || calls != i {
				t.Fatal(code, calls)
			}
			if code := ask(v, i, "旅行費1万円"); code != 409 || calls != i {
				t.Fatal(code, calls)
			}
		}
		if code := ask(s.Version, i, "予算を確認"); code != 200 || calls != i+1 {
			t.Fatal(code, calls)
		}
	}
	if !reflect.DeepEqual(book.Snapshot(), s) {
		t.Fatal("家計が変化")
	}
}
