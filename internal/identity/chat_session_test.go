package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// 外部処理が中断に応じず戻ってきても、次の照会と回答保存を行わない。
func TestChatSessionEnd(t *testing.T) {
	for _, end := range []string{"logout", "expiry"} {
		t.Run(end, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, k := ownerApp(t)
				web := login(t, s, k, "web")
				ios := login(t, s, k, "ios")
				b, err := consult.NewBook(consult.Snapshot{Version: "test", Start: "2032-02-13", End: "2032-02-16", Anchor: 15})
				if err != nil {
					t.Fatal(err)
				}
				id, err := b.StartThread()
				if err != nil {
					t.Fatal(err)
				}
				body, _ := json.Marshal(map[string]any{"Question": "残額を確認したい", "ThreadID": id})
				const path = "/v1/consult/chat"
				var calls int
				s.next = consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, func(ctx context.Context, turn consult.Turn) (string, error) {
					calls++
					if calls == 1 {
						if end == "logout" {
							check(t, call(s, "ios", ios, "/v1/logout", "{}"), 204)
						} else {
							time.Sleep(2 * time.Second)
						}
						if ctx.Err() == nil {
							t.Error("inference context still active")
						}
						return `{"Query":{"Kind":"budgets","Start":"2032-02-13","End":"2032-02-16"}}`, nil
					}
					return `{"Answer":"ok"}`, nil
				})
				if end == "expiry" {
					for _, e := range s.entries {
						if e.client == "ios" {
							e.until = time.Now().Add(time.Second)
						}
					}
				}
				w := call(s, "ios", ios, path, string(body))
				check(t, w, 401)
				if calls != 1 || w.Header().Get("X-Kavalan-Session") != "required" {
					t.Fatal("continued", calls)
				}
				check(t, call(s, "ios", ios, path, string(body)), 401)
				// 別端末は同じ会話の最初の回答をまだ送れる。
				check(t, call(s, "web", web, path, string(body)), 200)
				if calls != 2 {
					t.Fatal(calls)
				}
				fresh := login(t, s, k, "ios")
				check(t, call(s, "ios", fresh, path, `{"Question":"新しい相談"}`), 200)
				if calls != 3 {
					t.Fatal("relogin", calls)
				}
			})
		})
	}
}

func TestLogoutStopsParallelChats(t *testing.T) {
	s, k := ownerApp(t)
	cookie := login(t, s, k, "web")
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	s.next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-release
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("late"))
	})
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- call(s, "web", cookie, "/v1/consult/chat", "{}") }()
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			close(release)
			t.Fatal("start")
		}
	}
	out := call(s, "web", cookie, "/v1/logout", "{}")
	close(release)
	check(t, out, 204)
	for range 2 {
		w := <-results
		check(t, w, 401)
		if w.Header().Get("Content-Length") != "" {
			t.Fatal("stale response size")
		}
	}
}
