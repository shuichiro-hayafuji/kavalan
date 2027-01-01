package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestMountedBook(t *testing.T) {
	mux := http.NewServeMux()
	mountBook(mux, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		path      string
		get, post int
	}{
		{"cashflow", 204, 405}, {"day", 204, 204}, {"health", 204, 405}, {"meals", 204, 405}, {"facts/review", 405, 204}, {"facts/confirm", 405, 204}, {"confirm", 405, 204}, {"consult/query", 405, 204},
		{"consult/chat", 404, 404}, {"plan", 404, 404}, {"day/confirm", 404, 404}, {"mock-account", 404, 404}, {"facts/extract", 404, 404}, {"login/start", 404, 404}, {"setup", 404, 404}, {"future", 404, 404},
	} {
		for method, code := range map[string]int{"GET": tc.get, "POST": tc.post} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(method, "/v1/"+tc.path, nil))
			if w.Code != code {
				t.Fatal(method, tc.path, w.Code)
			}
		}
	}
}

func TestNoOwnerConnectors(t *testing.T) {
	b, err := consult.NewBook(consult.Snapshot{Version: "sample", Start: "2032-01-01", End: "2032-01-31", Anchor: 1})
	if err != nil {
		t.Fatal(err)
	}
	h := records(b, nil, nil, connections{})
	for path, code := range map[string]int{"consult/chat": 404, "day/microsoft/start": 404, "day/microsoft/finish": 404, "day/microsoft/disconnect": 404, "day/resume": 404, "day/confirm": 404, "day/trial": 503, "week/choices": 503, "week/review": 503, "setup": 409, "mock-account": 404, "plan/simulator/connect": 404, "plan/turn": 404, "plan/reply": 404, "facts/extract": 404} {
		body := "{}"
		if path == "week/review" {
			body = `{"Date":"2032-01-05"}`
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/"+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
}
