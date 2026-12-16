//go:build uichecks

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func uiBuild(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xcodebuild", args...)
	cmd.Dir = "../.."
	data, err := cmd.CombinedOutput()
	if err != nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, ": error:") {
				t.Log(line)
			}
		}
		t.Fatalf("xcodebuild: %v (%v)\n%s", err, ctx.Err(), data[max(0, len(data)-5000):])
	}
	return string(data)
}

func uiServer(t *testing.T, name string) *atomic.Int64 {
	t.Helper()
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("テスト専用に %s を確保できません。デモの起動状況を確認してください。%v", addr, err)
	}
	t.Cleanup(func() { listener.Close() })
	book := uiBook(t, name)
	if name == "testServiceName" {
		t.Cleanup(func() {
			state := book.Snapshot()
			for _, f := range state.Facts {
				if f.Category == "Studio 365" && f.Date == "2032-04-03" && f.Yen != nil && *f.Yen == -900 && len(state.Facts) == len(sample().Facts)+1 {
					return
				}
			}
			t.Error("サービス名、日付、支払額または件数が一致しません")
		})
	}
	if name == "testPendingAmountChoice" {
		t.Cleanup(func() {
			state := book.Snapshot()
			if len(state.Facts) != len(sample().Facts)+1 {
				t.Error("新規追加になっています")
				return
			}
			for _, f := range state.Facts {
				if f.ID == "pending" && (f.Date != "" || f.Confidence != "unknown") {
					t.Error("日付未定の別件を更新しています")
				}
				if f.ID == "missing-amount" && (f.Date != "2032-04-05" || f.Confidence != "estimated" || f.Yen == nil || *f.Yen != 7000) {
					t.Error("選んだ予定に金額が反映されていません")
				}
			}
		})
	}
	if name == "testMealBill" {
		t.Cleanup(func() {
			s := book.Snapshot()
			ledger, e := s.Ledger()
			if e != nil || len(s.Facts) != 1 || len(s.Purchases) != 1 || len(s.Food.Meals) != 1 || len(ledger.BillOptions) != 1 || ledger.BillOptions[0].Remaining != 473 || s.Budgets[0].Spent != 427 || s.Purchases[0].PaymentID != ledger.BillOptions[0].ID {
				t.Error("購入、食事または請求の割当が一致しません")
			}
		})
	}
	if name == "testReceiptReference" || name == "testReceiptPairs" {
		t.Cleanup(func() {
			state := book.Snapshot()
			ledger, err := state.Ledger()
			if err != nil || len(state.Food.Meals) != 1 || len(state.Purchases) != 1 || len(ledger.Linked) != 1 {
				t.Error("食事、購入、明細の照合が各1件になっていません")
				return
			}
			want := "bank/demo"
			if name == "testReceiptPairs" {
				want = "bank/other"
			}
			id := ledger.Linked[state.Purchases[0].PaymentID]
			if state.Evidence[id].Source != want {
				t.Error("保存した照合先が選択した明細と異なります")
			}
		})
	}
	if name == "testPeriodChoices" {
		t.Cleanup(func() {
			state := book.Snapshot()
			if len(state.Budgets) != 18 || len(state.Facts) != len(sample().Facts) {
				t.Error("2期間の反映件数が不正です")
				return
			}
			for _, b := range state.Budgets[12:] {
				if b.Start != "2032-07-15" && b.Start != "2032-08-15" || b.Category == "食費" && b.Limit != 34100 || b.Category != "食費" && b.Payment != b.Start {
					t.Error("複数月の予算の金額または支払日が不正です")
				}
			}
		})
	}
	if name == "testMonthlyBundleLifecycle" || name == "testReuseBundle" {
		t.Cleanup(func() {
			s := book.Snapshot()
			if name == "testReuseBundle" && (len(s.Schedule.BundleLinks) != 1 || s.Schedule.BundleLinks[0].Rule != "existing-video") {
				t.Error("既存の予定との対応がありません")
			}
			if len(s.Schedule.Monthly) != 1 || len(s.Schedule.Rules) != 2 || len(s.Facts) != len(sample().Facts)+7 {
				t.Error("合算請求の判断、継続予定、決済の件数が不正です")
			}
			want := map[string]int64{"Music/2032-04-12": -500}
			for m := 4; m <= 9; m++ {
				want[fmt.Sprintf("Video/2032-%02d-12", m)] = -445
			}
			for _, f := range s.Facts {
				if !strings.HasPrefix(f.ID, "series/") {
					continue
				}
				k := f.Category + "/" + f.Date
				if n, ok := want[k]; !ok || f.Yen == nil || *f.Yen != n {
					t.Error("サービス別の引落日または金額が不正です")
				}
				delete(want, k)
			}
			if len(want) > 0 {
				t.Error("終了前の利用分または継続分が欠けています")
			}
		})
	}
	if name == "testGroupBudget" {
		t.Cleanup(func() {
			state := book.Snapshot()
			want := map[string]int64{"食費": 34100, "日用品": 6100, "交際費": 12800}
			for _, row := range state.Budgets {
				if row.Start != "2032-08-15" {
					continue
				}
				if n, ok := want[row.Category]; !ok || row.Limit != n || row.Category != "食費" && row.Payment != row.Start {
					t.Error("新規予算の金額または一括日が一致しません")
				}
				delete(want, row.Category)
			}
			if len(want) > 0 || len(state.Facts) != len(sample().Facts) {
				t.Error("予算または入出金件数を確認してください")
			}
		})
	}
	if name == "testBalanceCandidate" {
		t.Cleanup(func() {
			snapshot := book.Snapshot()
			flow, err := snapshot.Cashflow()
			if err != nil || snapshot.AsOf != "2032-03-27T10:20:00+09:00" || snapshot.Opening != 12345 || !snapshot.Evidence["fixed"].Included ||
				len(flow.Required.Days) == 0 || flow.Required.Days[0].Closing != 13045 {
				t.Error("更新後の基準日時、金額、反映済み明細、当日残高を確認してください")
			}
		})
	}
	handler := uiHandler(t, book, name)
	var requests atomic.Int64
	srv := &http.Server{ReadTimeout: 10 * time.Second, WriteTimeout: 50 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		handler.ServeHTTP(w, r)
	})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	t.Cleanup(func() {
		srv.Close()
		if err := <-done; err != http.ErrServerClosed {
			t.Error(err)
		}
	})
	return &requests
}

func TestIsolatedUI(t *testing.T) {
	id := os.Getenv("KAVALAN_SIMULATOR")
	if !regexp.MustCompile("^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$").MatchString(id) {
		t.Fatal("KAVALAN_SIMULATOR にテスト用 iPhone シミュレータの UDID を指定してください")
	}
	source, err := os.ReadFile("../../ios/KavalanUITests/DiaryTests.swift")
	if err != nil {
		t.Fatal(err)
	}
	cases := regexp.MustCompile(`(?m)^\s*@MainActor func (test\w+)\(\)`).FindAllSubmatch(source, -1)
	if len(cases) == 0 || len(cases) != strings.Count(string(source), "func test") {
		t.Fatal("DiaryTests のテスト一覧を確認してください")
	}
	args := []string{
		"-project", "ios/Kavalan.xcodeproj", "-scheme", "Kavalan",
		"-destination", "platform=iOS Simulator,id=" + id,
		"-derivedDataPath", filepath.Join(t.TempDir(), "build"),
		"-parallel-testing-enabled", "NO",
	}
	built := false
	ready := false
	count := 0
	for _, match := range cases {
		name := string(match[1])
		t.Run(name, func(t *testing.T) {
			count++
			ready = false
			requests := uiServer(t, name)
			ready = true
			if !built {
				uiBuild(t, append(args, "build-for-testing")...)
				built = true
			}
			result := uiBuild(t, append(args, "test-without-building", "-only-testing:KavalanUITests/DiaryTests/"+name)...)
			if !strings.Contains(result, fmt.Sprintf("DiaryTests %s]' passed", name)) || requests.Load() == 0 {
				t.Fatalf("指定した画面テストの成功とデモへの接続を確認できません（通信 %d 件）\n%s", requests.Load(), result[max(0, len(result)-1400):])
			}
		})
		if count > 0 && (!built || !ready) {
			return
		}
	}
	if count == 0 {
		t.Fatal("対象の画面テストがありません")
	}
}
