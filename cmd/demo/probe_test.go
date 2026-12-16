//go:build localstack

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalProxyHealth(t *testing.T) {
	h := localAPI(withProbe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) })))
	for path, code := range map[string]int{"/v1/health?date=2032-02-14": 401, "/v1/health": 401, "/v1/healthz": 204} {
		r := httptest.NewRequest("GET", "http://"+localHost+path, nil)
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}
