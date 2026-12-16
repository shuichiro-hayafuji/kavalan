package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
)

var fixture = identity.Owner{Host: "app.example.invalid", Subject: "fixture", WebClient: "123-web.apps.googleusercontent.com", IOSClient: "123-ios.apps.googleusercontent.com"}

func TestConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	data, _ := json.Marshal(fixture)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if got, e := config(path); e != nil || got != fixture {
		t.Fatal(e)
	}
	for _, mode := range []os.FileMode{0644, 0640, 0700} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := config(path); err == nil {
			t.Fatal("unprotected config")
		}
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	if _, err := config(path + ".link"); err == nil {
		t.Fatal("symlink")
	}
	if err := os.WriteFile(path, append(data, data...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config(path); err == nil {
		t.Fatal("trailing config")
	}
}

func TestOwnerGateway(t *testing.T) {
	h, err := server(fixture, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Fatal("reached owner data") }))
	if err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{"web", "ios"} {
		for _, tc := range []struct {
			method, path string
			code         int
		}{
			{"GET", "healthz", 204}, {"GET", "health?date=2032-02-14", 401}, {"GET", "setup", 401}, {"POST", "setup", 401},
			{"POST", "mock-account", 401}, {"GET", "day", 401}, {"POST", "day", 401}, {"POST", "login/start", 200},
		} {
			r := httptest.NewRequest(tc.method, "http://"+fixture.Host+"/v1/"+tc.path, strings.NewReader("{}"))
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("Origin", "https://"+fixture.Host)
			r.Header.Set("X-Kavalan-Client", client)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatal(client, tc, w.Code)
			}
			if tc.path == "login/start" && (!strings.Contains(w.Body.String(), "Nonce") || len(w.Result().Cookies()) != 1) {
				t.Fatal("start")
			}
			if tc.path == "login/start" {
				var reply map[string]string
				if json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply["Nonce"]) != 43 {
					t.Fatal("challenge")
				}
				delete(reply, "Nonce")
				if client == "web" {
					if reply["WebClient"] != fixture.WebClient {
						t.Fatal("missing web client")
					}
					delete(reply, "WebClient")
				}
				if len(reply) != 0 {
					t.Fatal("unexpected public field")
				}
			}
		}
	}
}

func TestRestart(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "kavalan-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	path := filepath.Join(dir, "api.sock")
	for range 2 {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		result := make(chan error, 1)
		go func() { result <- serve(ctx, path, http.NotFoundHandler()) }()
		for {
			if info, err := os.Stat(path); err == nil && info.Mode().Perm() == 0660 {
				break
			}
			select {
			case err := <-result:
				cancel()
				t.Fatalf("stopped: %v", err)
			case <-time.After(time.Millisecond * 5):
			}
		}
		c, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		c.Close()
		cancel()
		if err := <-result; err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("socket left behind")
		}
	}
}
