//go:build swiftchecks

package plan

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func TestSimulatorSwift(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "connect")
	cmd := exec.CommandContext(ctx, "xcrun", "swiftc", "-D", "KAVALAN_SWIFT_CHECK", "-enable-bare-slash-regex", "-o", binary, "../../ios/Kavalan/LocalAPI.swift", "../../ios/Kavalan/Cash.swift", "../../ios/Kavalan/BudgetChat.swift", "../../ios/Checks/SimulatorCheck.swift")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v %s", err, out)
	}
	c := fresh(t)
	c.Welcomed = true
	c.active = &session{browser: "local", model: "test", token: "dummy", expires: time.Now().Add(time.Hour)}
	b, err := consult.NewBook(consult.Snapshot{Version: "v", Start: "2031-03-15", End: "2031-04-14", Anchor: 15, Opening: 900})
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		calls.Add(1)
		return response(200, delta(`{"Answer":"ok"}`)+done)
	})
	handler := c.Wrap(consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	var input struct{ Code string }
	if err := json.Unmarshal(visit(handler, "/v1/plan/simulator/issue", "local", "{}").Body.Bytes(), &input); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.Header.Get("Origin") != "http://"+r.Host {
			t.Error("origin")
		}
		if r.Header.Get("Cookie") != "" {
			t.Error("cookie")
		}
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil || host != "127.0.0.1" {
		t.Fatal("loopback")
	}
	cmd = exec.CommandContext(ctx, binary)
	cmd.Env = append(os.Environ(), "KAVALAN_CHECK_PORT="+port, "KAVALAN_CHECK_CODE="+input.Code)
	if err := cmd.Run(); err != nil || calls.Load() != 2 {
		t.Fatal("Swift connection", err, calls.Load())
	}
}
