package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
)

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
			link.replace(graphAccess{})
			link.replace(access)
		}
	})
	for range 50 {
		if got := call(h); got != 200 && got != 404 {
			t.Error("partial grant", got)
		}
	}
	wg.Wait()
	link.replace(graphAccess{})
	if call(h) != 404 || call(other) != 404 || link.initial.graph != nil {
		t.Fatal("stale access")
	}
}
