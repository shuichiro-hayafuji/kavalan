//go:build localstack

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalProxy(t *testing.T) {
	h := localAPI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	const trusted = "https://" + localHost
	for _, tc := range []struct {
		method, host, proto, origin string
		status                      int
	}{
		{"GET", localHost, "https", "", 204},
		{"POST", localHost, "https", trusted, 204},
		{"POST", localHost, "http", trusted, 403},
		{"POST", localHost, "https", "", 403},
		{"POST", localHost, "https", "https://other.invalid", 403},
		{"GET", "other.invalid", "https", "", 403},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/v1/day", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-Forwarded-Proto", tc.proto)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%+v got %d", tc, w.Code)
		}
	}
}
