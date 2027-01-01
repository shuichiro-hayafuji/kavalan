//go:build swiftchecks

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"golang.org/x/text/encoding/japanese"
)

func runCheckCommand(t *testing.T, port string, name string, args ...string) string {
	t.Helper()
	limit := 2 * time.Minute
	// MacのVisionは初回のモデル準備だけで約115秒かかる場合がある。
	if filepath.Base(name) == "Receipt" || filepath.Base(name) == "ReceiptTrial" {
		limit = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "KAVALAN_CHECK_PORT="+port)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", filepath.Base(name), err, out[:min(len(out), 3000)])
	}
	return strings.TrimSpace(string(out))
}

// 週次取得の停止結果と成功結果は本体のCLIから生成する。
func weeklySamples(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	cli := filepath.Join(root, "statement")
	runCheckCommand(t, "", "go", "build", "-o", cli, "../statement")
	var files []string
	for _, outcome := range []string{"locked", "saved"} {
		dir := runCheckCommand(t, "", cli, "begin", root, "smbc", "alpha", "2032-04-01", "2032-04-30")
		if outcome == "saved" {
			csv := "kind,source,id,date,yen,category,confidence,included\nbank,alpha,ref,2032-04-15,97,架空,confirmed,false\n"
			if err := os.WriteFile(filepath.Join(dir, "statement.csv"), []byte(csv), 0600); err != nil {
				t.Fatal(err)
			}
		}
		runCheckCommand(t, "", cli, "finish", dir, outcome)
		files = append(files, filepath.Join(dir, "result.statement"))
	}
	return files
}

// 同じ別名と引落日を使い、サービス間で請求が混ざらないことも確認する。
func weeklyCardSamples(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	cli := filepath.Join(root, "statement")
	runCheckCommand(t, "", "go", "build", "-o", cli, "../statement")
	var files []string
	for _, sample := range []struct {
		service    string
		withScreen bool
	}{{"myjcb", false}, {"myjcb", true}, {"amex", true}, {"smbc", false}} {
		service := sample.service
		dir := runCheckCommand(t, "", cli, "begin", root, service, "shared", "2032-04-01", "2032-04-30")
		for _, ext := range []string{".csv", ".json"} {
			if ext == ".json" && !sample.withScreen {
				continue
			}
			name := service + ext
			raw, err := os.ReadFile(filepath.Join("../statement/testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			// 共通の架空明細の引落日をデモの予測期間内に移す。
			data := []byte(strings.NewReplacer("2032/02/15", "2032/04/10", "2032-02-15", "2032-04-10").Replace(string(raw)))
			if ext == ".csv" {
				if service == "myjcb" && !sample.withScreen {
					data = append(data, []byte("見本,見本,2032/01/10,架空保留,456,Ｃリ,,,,国内,,\n")...)
				}
				data, err = japanese.ShiftJIS.NewEncoder().Bytes(data)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				name = "bill.json"
			}
			if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		runCheckCommand(t, "", cli, "finish", dir, service+"_csv")
		files = append(files, filepath.Join(dir, "result.statement"))
	}
	return files
}

func runSwiftCheck(t *testing.T, binary string, args ...string) {
	t.Helper()
	book, err := consult.NewBook(sample())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	defer srv.Close()
	host := srv.Listener.Addr().String()
	ip, port, err := net.SplitHostPort(host)
	if err != nil || ip != "127.0.0.1" {
		t.Fatal(host, err)
	}
	handler := localHandlerAt(book, nil, host)
	var called atomic.Bool
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		handler.ServeHTTP(w, r)
	})
	srv.Start()
	runCheckCommand(t, port, binary, append([]string{"--demo"}, args...)...)
	if !called.Load() {
		t.Fatal("デモAPIへのアクセスがありません")
	}
}

func TestSwiftChecks(t *testing.T) {
	const budget = "LocalAPI Cash BudgetChat FactInput"
	const fact = budget
	const statement = fact + " Statement"
	const billing = statement + " Billing"
	for _, check := range []struct{ name, sources string }{
		{"Weekly", "LocalAPI Weekly"}, {"Diary", "LocalAPI"}, {"Cash", budget}, {"Budget", budget}, {"Fact", fact},
		{"FinanceJourney", statement}, {"Statement", statement}, {"WeeklyStatement", statement}, {"Billing", billing}, {"WeeklyCard", billing},
		{"Recurrence", fact + " Billing"}, {"Monthly", billing + " Monthly"},
		{"Purchase", statement + " Receipt Meals PurchaseBook"}, {"Receipt", "LocalAPI Meals Receipt"},
		{"ReceiptTrial", "Receipt"}, {"OwnerTask", "LocalAPI OwnerTask"},
		{"OwnerCalendar", "LocalAPI Weekly OwnerCalendar"},
	} {
		t.Run(check.name, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), check.name)
			args := []string{"swiftc", "-D", "KAVALAN_SWIFT_CHECK", "-enable-bare-slash-regex", "-o", binary}
			for _, name := range strings.Fields(check.sources) {
				args = append(args, "../../ios/Kavalan/"+name+".swift")
			}
			runCheckCommand(t, "", "xcrun", append(args, "../../ios/Checks/"+check.name+"Check.swift")...)
			if check.name == "ReceiptTrial" {
				t.Log(runCheckCommand(t, "", binary))
				return
			}
			if check.name == "WeeklyCard" {
				runSwiftCheck(t, binary, weeklyCardSamples(t)...)
				return
			}
			if check.name == "WeeklyStatement" {
				runSwiftCheck(t, binary, weeklySamples(t)...)
				return
			}
			runSwiftCheck(t, binary)
			if check.name == "Billing" {
				t.Run("Risk", func(t *testing.T) { runSwiftCheck(t, binary, "--risk") })
			}
		})
	}
}
