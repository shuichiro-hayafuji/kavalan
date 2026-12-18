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
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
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
		go func() { result <- unixhttp.Serve(ctx, path, http.NotFoundHandler()) }()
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

func TestAbnormalStop(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "kavalan-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "api.sock")
	stopped, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stopped.SetUnlinkOnClose(false)
	if err = stopped.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- unixhttp.Serve(ctx, path, http.NotFoundHandler()) }()
	for {
		c, e := net.DialTimeout("unix", path, 100*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		select {
		case e := <-result:
			t.Fatal("restart", e)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if e := unixhttp.Serve(ctx, path, http.NotFoundHandler()); e == nil {
		t.Fatal("second server")
	}
	c, e := net.DialTimeout("unix", path, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	c.Close()
	cancel()
	if e = <-result; e != nil {
		t.Fatal(e)
	}
}

func TestRefuseSocketReplacement(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "kavalan-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	live := filepath.Join(dir, "live")
	ln, err := net.Listen("unix", live)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	file, link := filepath.Join(dir, "file"), filepath.Join(dir, "link")
	if err = os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(live, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{live, file, link} {
		before, e := os.Lstat(path)
		if e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		e = unixhttp.Serve(ctx, path, http.NotFoundHandler())
		cancel()
		if e == nil {
			t.Fatal("accepted", path)
		}
		if after, e := os.Lstat(path); e != nil || !os.SameFile(before, after) {
			t.Fatal("replaced", path)
		}
	}
}

func TestOwnerConfigFields(t *testing.T) {
	client, _ := json.Marshal([]string{"https://" + fixture.Host, fixture.WebClient, fixture.IOSClient})
	path := filepath.Join(t.TempDir(), "reordered.json")
	reordered := `{"Subject":"fixture","Host":"app.example.invalid","IOSClient":"123-ios.apps.googleusercontent.com","WebClient":"123-web.apps.googleusercontent.com"}`
	if err := os.WriteFile(path, []byte(reordered), 0400); err != nil {
		t.Fatal(err)
	}
	if got, err := config(path); err != nil || got != fixture || !checkClient(path, strings.NewReader(string(client))) {
		t.Fatal("reordered config refused")
	}
	data, _ := json.Marshal(fixture)
	for name, raw := range map[string]string{
		"other subject":     strings.TrimSuffix(string(data), "}") + `,"Subject":"other"}`,
		"escaped duplicate": strings.TrimSuffix(string(data), "}") + `,"Subj\u0065ct":"other"}`,
		"case variant":      strings.Replace(string(data), `"Subject"`, `"subject"`, 1),
		"same client twice": `{"WebClient":"` + fixture.WebClient + `",` + string(data[1:]),
		"unknown":           `{"Other":true,` + string(data[1:]),
		"missing":           strings.Replace(string(data), `"Subject":"fixture",`, "", 1),
		"null":              strings.Replace(string(data), `"fixture"`, "null", 1),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "owner.json")
			if !json.Valid([]byte(raw)) {
				t.Fatal("fixture")
			}
			if err := os.WriteFile(path, []byte(raw), 0400); err != nil {
				t.Fatal(err)
			}
			if got, err := config(path); err != identity.ErrDenied || got != (identity.Owner{}) {
				t.Error("ambiguous owner configuration accepted")
			}
			if checkClient(path, strings.NewReader(string(client))) {
				t.Error("client check accepted ambiguous configuration")
			}
		})
	}
}

func TestCheckClient(t *testing.T) {
	path := filepath.Join(t.TempDir(), "owner.json")
	data, _ := json.Marshal(fixture)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	pair := func(fields ...string) string {
		b, _ := json.Marshal(fields)
		return string(b)
	}
	host, web, ios := "https://"+fixture.Host, fixture.WebClient, fixture.IOSClient
	valid := pair(host, web, ios)
	if !checkClient(path, strings.NewReader(valid)) {
		t.Fatal("matching client refused")
	}
	for _, bad := range []string{
		"", "null", "{", pair(host, web), pair(host, web, ios, fixture.Subject),
		pair("https://other.example.invalid", web, ios), pair(host, ios, web),
		pair(host, "123-other.apps.googleusercontent.com", ios),
		pair(host, web, "123-other.apps.googleusercontent.com"),
		valid + valid, valid + strings.Repeat(" ", 4097),
	} {
		if checkClient(path, strings.NewReader(bad)) {
			t.Fatal("invalid client accepted")
		}
	}
	if checkClient(path+".missing", strings.NewReader(valid)) {
		t.Fatal("missing server configuration")
	}
}
