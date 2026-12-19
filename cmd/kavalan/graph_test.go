package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

// 初期状態の注入は架空のサーバー試験だけで使う。
func newGraphLink(access graphAccess) *graphLink {
	access.scopes = slices.Clone(access.scopes)
	return &graphLink{binding: graphBinding{subject: "fixture", targets: access.targets, taskOptions: access.taskOptions}, initial: access}
}

func TestGraphRelink(t *testing.T) {
	b, err := consult.NewBook(consult.Snapshot{Version: "sample", Start: "2032-01-01", End: "2032-01-31", Anchor: 1})
	if err != nil {
		t.Fatal(err)
	}
	q, client, targets := msgraph.NewDemo()
	access := graphAccess{graph: client, targets: targets, scopes: []string{"Tasks.ReadWrite"}, taskOptions: true}
	link := newGraphLink(access)
	h := records(b, q, nil, connections{graph: link})
	other := records(b, q, nil, connections{graph: link})
	call := func(handler http.Handler) int {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("POST", "/v1/day/task-access", strings.NewReader("{}")))
		return w.Code
	}
	if call(h) != 200 || call(other) != 404 {
		t.Fatal("shared connection")
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 20 {
			link.disconnect()
			if !link.reconnect(t.Context(), "fixture", client, access.scopes) {
				t.Error("reconnect")
			}
		}
	})
	for range 50 {
		if got := call(h); got != 200 && got != 404 {
			t.Error("partial grant", got)
		}
	}
	wg.Wait()
	link.disconnect()
	if call(h) != 404 || call(other) != 404 || link.initial.graph != nil {
		t.Fatal("stale access")
	}
}

func TestGraphAccountBinding(t *testing.T) {
	q, client, targets := msgraph.NewDemo()
	b, err := consult.NewBook(consult.Snapshot{Version: "sample", Start: "2032-01-01", End: "2032-01-31", Anchor: 1})
	if err != nil {
		t.Fatal(err)
	}
	targets.ToDo.ID = "previous-list"
	link := &graphLink{binding: graphBinding{subject: "person", targets: targets, taskOptions: true}}
	h := records(b, q, nil, connections{graph: link})
	call := func(path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/day/"+path, strings.NewReader("{}")))
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
	scopes := []string{"Tasks.ReadWrite", "Calendars.ReadWrite"}
	for _, subject := range []string{"other", ""} {
		if !link.reconnect(t.Context(), "person", client, scopes) {
			t.Fatal("owner")
		}
		call("calendar-access", 200)
		call("task-access", 403)
		report := call("destinations", 200)
		if !strings.Contains(report, "指定した保存先と異なります") || strings.Contains(report, "previous-list") {
			t.Fatal("inspection")
		}
		if link.reconnect(t.Context(), subject, client, scopes) {
			t.Fatal("unexpected subject")
		}
		call("calendar-access", 404)
		call("task-access", 404)
		call("history", 200)
	}
}

func (l *graphLink) reconnect(ctx context.Context, subject string, client *msgraph.Client, scopes []string) bool {
	return l.applyGrant(ctx, l.beginReconnect(), subject, client, scopes)
}
