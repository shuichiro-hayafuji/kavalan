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
	cmd := exec.CommandContext(ctx, "xcrun", "swiftc", "-D", "KAVALAN_SWIFT_CHECK", "-enable-bare-slash-regex", "-o", binary, "../../ios/Kavalan/LocalAPI.swift", "../../ios/Kavalan/Cash.swift", "../../ios/Kavalan/BudgetChat.swift", "../../ios/Kavalan/FactInput.swift", "../../ios/Checks/SimulatorCheck.swift")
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
		switch calls.Add(1) {
		case 4:
			var payload struct{ Input []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Input) != 1 || payload.Input[0].Content != `["銀行アプリの残高は12,345円でした。3月27日10:20に確認しました。"]` {
				t.Error("unexpected balance input")
			}
			return response(200, delta(`{"Date":"3月27日","Time":"10:20","Amount":"12,345円","Source":"銀行アプリ"}`)+done)
		case 3:
			var payload struct{ Input []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Input) != 1 || payload.Input[0].Content != `["毎月20日に口座から教材費を2,400円支払っています。4月と8月は6,000円増額です。"]` {
				t.Error("unexpected recurring input")
			}
			return response(200, delta(`{"Category":"教材費","Day":"20日","Normal":"2,400円","Special":"6,000円","Months":["4月","8月"],"Direction":"支払って","Increase":"増額"}`)+done)
		}
		return response(200, delta(`{"Answer":"ok"}`)+done)
	})
	mux := http.NewServeMux()
	mux.Handle("POST /v1/facts/balance-extract", consult.BalanceExtraction(b, c.ExtractBalance))
	mux.Handle("POST /v1/facts/recurring-extract", consult.RecurringExtraction(b, c.ExtractRecurring))
	mux.HandleFunc("POST /v1/facts/extract", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Text string }
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.Text != "教材費を支払い" {
			t.Error("unexpected input")
		}
		w.Write([]byte(`{"Version":"v","AsOf":"2031-03-15","Groups":[{"Line":1,"Problem":"金額を確認してください。"}]}`))
	})
	mux.Handle("/", consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, c.Next))
	handler := c.Wrap(mux)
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
	if err := json.Unmarshal(visit(handler, "/v1/plan/simulator/issue-facts", "local", "{}").Body.Bytes(), &input); err != nil {
		t.Fatal(err)
	}
	cmd = exec.CommandContext(ctx, binary, "--facts")
	cmd.Env = append(os.Environ(), "KAVALAN_CHECK_PORT="+port, "KAVALAN_CHECK_CODE="+input.Code)
	if err := cmd.Run(); err != nil || calls.Load() != 4 || b.Snapshot().Version != "v" {
		t.Fatal("Swift facts", err, calls.Load())
	}
}
