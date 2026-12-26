package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

func TestLocalOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "candidate")
	calls := 0
	h := handler([]byte("js"), "client", "nonce", func(ctx context.Context, raw string) (string, error) {
		calls++
		if raw != "credential" {
			return "", identity.ErrDenied
		}
		return "sample", nil
	}, func(sub string) error { return save(dir, sub) })
	const start = "/v1/login/start"
	const end = "/v1/login/finish"
	send := func(target, from, path string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "http://"+target+path, strings.NewReader(`"credential"`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Kavalan-Client", "web")
		r.Header.Set("Origin", from)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "sample") || strings.Contains(w.Body.String(), "credential") {
			t.Fatalf("%s: %d, want %d", path, w.Code, want)
		}
		if want == 200 && !strings.Contains(w.Body.String(), `"Nonce":"nonce"`) {
			t.Fatal("nonce missing")
		}
	}
	send(host, origin, end, 403)
	send("other.invalid", origin, start, 403)
	send(host, origin, start, 200)
	send(host, origin, start, 403)
	send(host, "https://other.invalid", end, 403)
	send(host, "", end, 403)
	send(host, origin, end+"?x=1", 403)
	send(host, origin, "/v1/cashflow", 404)
	if calls != 0 {
		t.Fatal("unexpected verification")
	}
	send(host, origin, end, 204)
	send(host, origin, end, 403)
	if calls != 1 {
		t.Fatal("reused verification")
	}
	if save(dir, "different") == nil {
		t.Fatal("overwrote previous result")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("unexpected files")
	}
	file := filepath.Join(dir, "google-subject.candidate")
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "sample\n" {
		t.Fatal("not subject only")
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private file required")
	}
}
func TestCandidateRejected(t *testing.T) {
	for _, raw := range []string{`"unsigned"`, `""`, `"extra" true`, strings.Repeat("x", 16387)} {
		h := handler(nil, "client", "nonce", func(context.Context, string) (string, error) { return "", identity.ErrDenied }, func(string) error { t.Fatal("saved invalid token"); return nil })
		for _, step := range []string{"start", "finish"} {
			r := httptest.NewRequest("POST", origin+"/v1/login/"+step, strings.NewReader(raw))
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Kavalan-Client", "web")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if step == "finish" && w.Code != 400 && w.Code != 401 {
				t.Fatal(w.Code)
			}
		}
	}
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if save(link, "candidate") == nil {
		t.Fatal("followed alias")
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if save(dir, "candidate") == nil {
		t.Fatal("directory is not private")
	}
}
