//go:build uichecks

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
)

func uiHandler(t *testing.T, book *consult.Book, name string) http.Handler {
	var expected, answer string
	switch name {
	case "testOwnerSlowSession", "testOwnerMicrosoftDisconnect", "testOwnerStoredHistory", "testOwnerRetainActivity", "testOwnerSourceTask", "testOwnerCandidates", "testOwnerCalendar", "testOwnerTaskHistory", "testOwnerLoginRetry", "testOwnerLogoutRetry", "testOwnerRelaunch", "testOwnerDayCancel", "testOwnerWeekConflict", "testOwnerStaleConsultation", "testOwnerResume", "testOwnerReadBack", "testOwnerLogout", "testOwnerInputExpiry", "testOwnerPhotoRetry", "testOwnerPhotoExpiry", "testOwnerPhotoRecheck":
		return uiOwner(t, book, name)
	case "testChatVersionConflict", "testExpenseVersionConflict":
		conflictAt := int64(1)
		if name == "testExpenseVersionConflict" {
			conflictAt = 2
		}
		h := localHandler(book, nil)
		var calls atomic.Int64
		t.Cleanup(func() {
			if calls.Load() != conflictAt+1 {
				t.Errorf("手動再送を含む質問が%d件です", calls.Load())
			}
		})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/consult/chat" && calls.Add(1) == conflictAt {
				state := book.Snapshot()
				row := state.Facts[0]
				n := *row.Yen - 100
				row.Yen = &n
				review, e := book.ReviewFacts(consult.Intake{Version: state.Version, Rows: []consult.Candidate{{Fact: row, Select: true, Evidence: consult.Evidence{Source: "別端末の見本"}}}})
				if e != nil {
					t.Error(e)
					w.WriteHeader(500)
					return
				}
				if _, e = book.Import(consult.ConfirmImport{ID: review.ID, Version: state.Version, OperationID: "other-screen"}); e != nil {
					t.Error(e)
					w.WriteHeader(500)
					return
				}
				recorder := httptest.NewRecorder()
				h.ServeHTTP(recorder, r)
				if recorder.Code != http.StatusConflict {
					t.Errorf("更新前の画面からの質問が拒否されませんでした。HTTP %d", recorder.Code)
				}
				w.WriteHeader(recorder.Code)
				return
			}
			h.ServeHTTP(w, r)
		})
	case "testPendingConflict":
		h := localHandler(book, nil)
		before := book.Snapshot().Version
		var reads, questions atomic.Int64
		t.Cleanup(func() {
			if reads.Load() != 1 || questions.Load() != 2 || before != book.Snapshot().Version {
				t.Errorf("予定の競合後の照会回数と保存状態を確認してください。予定取得%d件、質問%d件", reads.Load(), questions.Load())
			}
		})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/facts/pending":
				reads.Add(1)
				w.WriteHeader(http.StatusConflict)
				return
			case "/v1/consult/chat":
				questions.Add(1)
			}
			h.ServeHTTP(w, r)
		})
	case "testOpeningBalance":
		return startHandler(nil, demoStorage{}, nil, addr)
	case "testQuestionRecovery", "testRetrieveAnswer":
		h := localHandler(book, nil)
		var calls, threads, lookups atomic.Int64
		before := book.Snapshot().Version
		t.Cleanup(func() {
			var want, wantLookup int64 = 2, 0
			if name == "testRetrieveAnswer" {
				want, wantLookup = 1, 1
			}
			if calls.Load() != want || threads.Load() != want || lookups.Load() != wantLookup || book.Snapshot().Version != before {
				t.Errorf("相談%d件、質問%d件。家計の版と手動再送を確認してください", threads.Load(), calls.Load())
			}
		})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/consult/reply" {
				lookups.Add(1)
			}
			if r.URL.Path == "/v1/threads" {
				threads.Add(1)
			}
			if r.URL.Path == "/v1/consult/chat" && calls.Add(1) == 1 {
				// 回答ができた後、端末に届く前に通信が切れた場合を再現する。
				recorder := httptest.NewRecorder()
				h.ServeHTTP(recorder, r)
				if recorder.Code != 200 {
					t.Error("相談の初回応答を作れませんでした")
				}
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			h.ServeHTTP(w, r)
		})
	case "testRecheckAllocation", "testRecheck", "testRecheckDaily", "testRecheckOffset", "testRecheckPeriod":
		h := localHandler(book, nil)
		var changed atomic.Bool
		t.Cleanup(func() {
			s := book.Snapshot()
			if name == "testRecheckAllocation" {
				if s.Budgets[0].Limit != 34100 || s.Budgets[1].Limit != 8500 || s.Budgets[2].Limit != 14500 || *s.Facts[0].Yen != -15800 {
					t.Error("更新後の配分と支払額が一致しません")
				}
				return
			}
			if name == "testRecheckOffset" || name == "testRecheckPeriod" {
				if s.Budgets[0].Limit != 37200 || s.Budgets[2].Limit != 21400 || *s.Facts[0].Yen != -5800 {
					t.Error("食費の予算、交際費の再調整額または訂正した支出が一致しません")
				}
				return
			}
			saved := s.Budgets[5].Limit == 14800
			if name == "testRecheckDaily" {
				saved = s.Budgets[0].Limit == 37200
			}
			if !saved || s.Facts[1].Date != "2032-04-18" || *s.Facts[1].Yen != 78600 {
				t.Error("最新の入金と再採用した予算が一致しません")
			}
		})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/confirm" && changed.CompareAndSwap(false, true) {
				state := book.Snapshot()
				row := state.Facts[1]
				n := int64(78600)
				row.Date = "2032-04-18"
				if name == "testRecheckOffset" || name == "testRecheckPeriod" {
					row = state.Facts[0]
					n = -5800
				} else if name == "testRecheckAllocation" {
					row = state.Facts[0]
					n = -15800
				}
				row.Yen = &n
				rev, e := book.ReviewFacts(consult.Intake{Version: state.Version, Rows: []consult.Candidate{{Fact: row, Select: true, Evidence: consult.Evidence{Source: "見本の訂正"}}}})
				if e != nil {
					t.Error(e)
				}
				if _, e = book.Import(consult.ConfirmImport{ID: rev.ID, Version: state.Version, OperationID: "another-device"}); e != nil {
					t.Error(e)
				}
			}
			h.ServeHTTP(w, r)
		})
	case "testConnectedBudget":
		expected = "食費は1日いくら使える？"
		answer = `{"Answer":"食費の確認を受け付けました。"}`
	case "testConnectedBalance":
		expected = `["3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ"]`
		answer = `{"Date":"3月27日","Time":"10:20","Amount":"12,345円","Source":"銀行アプリ"}`
	case "testConnectedInput":
		expected = `["4月3日に交通費を2400円支払い"]`
		answer = `[{"Action":"add","Category":"交通費","Date":"4月3日","Amount":"2400円","Direction":"out"}]`
	case "testConnectedRecurrence":
		expected = `["教材費は毎月20日に2,400円を支払い、4月と8月は6,000円"]`
		answer = `{"Category":"教材費","Day":"20日","Normal":"2,400円","Special":"6,000円","Months":["4月","8月"],"Direction":"支払い","Increase":""}`
	default:
		return localHandler(book, nil)
	}
	var calls atomic.Int64
	before := book.Snapshot().Version
	t.Cleanup(func() {
		if calls.Load() != 1 || book.Snapshot().Version != before {
			t.Errorf("モデル呼び出し %d 回。送信回数と未反映の状態を確認してください", calls.Load())
		}
	})
	connection := plan.UIConnection(t, name != "testConnectedBudget", func(input string) string {
		calls.Add(1)
		if name == "testConnectedBudget" {
			var turn consult.Turn
			if json.Unmarshal([]byte(input), &turn) != nil {
				t.Error("質問を読み取れません")
			}
			input = turn.Question
		}
		if input != expected {
			t.Error("送信内容が入力と一致しません")
		}
		return answer
	})
	return localHandler(book, connection)
}

func TestUIConnection(t *testing.T) {
	for _, tc := range []struct{ name, path, body, want string }{
		{"testConnectedBudget", "consult/chat", `{"Question":"食費は1日いくら使える？"}`, "食費の確認を受け付けました。"},
		{"testConnectedBalance", "facts/balance-extract", `{"Version":"demo","Text":"3月27日 10:20時点の残高は12,345円、取得元：銀行アプリ"}`, `"AsOf":"2032-03-27T10:20:00+09:00"`},
		{"testConnectedInput", "facts/extract", `{"Text":"4月3日に交通費を2400円支払い"}`, `"Yen":-2400`},
		{"testConnectedRecurrence", "facts/recurring-extract", `{"Version":"demo","Text":"教材費は毎月20日に2,400円を支払い、4月と8月は6,000円"}`, `"4":-6000`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := uiHandler(t, uiBook(t, tc.name), tc.name)
			send := func(path, body, key string) string {
				req := httptest.NewRequest("POST", "http://"+addr+"/v1/"+path, strings.NewReader(body))
				req.Header.Set("Origin", "http://"+addr)
				req.Header.Set("Content-Type", "application/json")
				if key != "" {
					req.Header.Set("X-Kavalan-Simulator", key)
					req.Header.Set("X-Kavalan-Plan", "chatgpt")
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != 200 {
					t.Fatalf("%s: %d", path, w.Code)
				}
				return w.Body.String()
			}
			path := "plan/simulator/connect"
			if tc.path != "consult/chat" {
				path += "-facts"
			}
			var v struct{ Key string }
			if json.Unmarshal([]byte(send(path, `{"Code":"01234567"}`, "")), &v) != nil || v.Key == "" {
				t.Fatal("接続失敗")
			}
			if !strings.Contains(send(tc.path, tc.body, v.Key), tc.want) {
				t.Fatal("期待した候補がありません")
			}
		})
	}
}
