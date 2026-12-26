//go:build uichecks

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

// ループバックの画面テストだけで認証応答を再現する。署名とSecure Cookieはidentity側で検証する。
func uiOwner(t *testing.T, book *consult.Book, name string) http.Handler {
	t.Helper()
	next := localHandler(book, nil)
	var lines, tasks int
	if name == "testOwnerWeekConflict" {
		next = competingWeek(t, next)
	}
	var mu sync.Mutex
	var active bool
	var disconnected bool
	expiredSaves := 0
	slow := name == "testOwnerSlowSession"
	retry := name == "testOwnerLoginRetry"
	retryLogout := name == "testOwnerLogoutRetry"
	relaunch := name == "testOwnerRelaunch"
	var reopened bool
	logouts := 0
	var conflicts, checks, finishes int
	var started bool
	var reads, count, lists int
	var original, selected string
	writes := 0
	stale := name == "testOwnerStaleConsultation"
	var ends time.Time
	const cookie = "kavalan_ui_test"
	nonce := strings.Repeat("a", 43)
	if name == "testOwnerReadBack" {
		now := time.Now()
		for i := -1; i <= 1; i++ {
			day := now.AddDate(0, 0, i).Format(time.DateOnly)
			if _, err := book.SaveDay(consult.DayChange{Date: day, OperationID: "weight-" + day, Revision: i + 1, Grams: 64250}); err != nil {
				t.Fatal(err)
			}
		}
	}
	retryPhoto := name == "testOwnerPhotoRetry"
	var photoIDs []string
	recheckPhoto := name == "testOwnerPhotoRecheck"
	if retryPhoto || recheckPhoto || name == "testOwnerPhotoExpiry" {
		now := time.Now()
		for i := -1; i <= 1; i++ {
			day := now.AddDate(0, 0, i).Format(time.DateOnly)
			var imageData bytes.Buffer
			if err := png.Encode(&imageData, image.NewGray(image.Rect(0, 0, 18+i, 24))); err != nil {
				t.Fatal(err)
			}
			if _, err := book.SaveDay(consult.DayChange{Date: day, OperationID: "sample-" + day, Revision: i + 1, Photo: imageData.Bytes()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		if name == "testOwnerResume" && (count != 2 || active) {
			t.Error("continuation or logout")
		}
		if stale && (lists != 2 || count != 0 || active) {
			t.Error("sent stale consultation or no logout")
		}
		if name == "testOwnerDayCancel" {
			first, e1 := book.Day(original)
			picked, e2 := book.Day(selected)
			if writes != 1 || original == selected || e1 != nil || e2 != nil || first.Grams != 0 || len(first.Photos) != 0 || picked.Grams != 0 || len(picked.Photos) != 1 || picked.Revision != 1 {
				t.Errorf("中止と保存後の記録が一致しません %d %s %s", writes, original, selected)
			}
		}
		if retry && (conflicts != 1 || checks == 0 || finishes != 1 || active) {
			t.Error("再試行時のセッション確認またはログアウトが未完了です", conflicts, checks, finishes)
		}
		if (name == "testOwnerCalendar" || name == "testOwnerTaskHistory") && count != 1 {
			t.Error("照合回数", count)
		}
		if (name == "testOwnerCalendar" || name == "testOwnerTaskHistory") && (writes != 1 || lists != 1) {
			t.Error("unexpected registration operations", writes, lists)
		}
		if name == "testOwnerSourceTask" && (writes != 1 || lists != 2) {
			t.Error("元タスクの登録または照合回数が一致しません", writes, lists)
		}
		if name == "testOwnerCandidates" && (lines != 1 || tasks != 2) {
			t.Error("候補の要求回数が一致しません", lines, tasks)
		}
		if retryLogout && (logouts != 2 || active || finishes != 1) {
			t.Error("ログアウト再試行の結果が一致しません", logouts, active, finishes)
		}
		if name == "testOwnerInputExpiry" && (expiredSaves != 1 || finishes != 2) {
			t.Error("保存時の失効または再ログインを確認できません", expiredSaves, finishes)
		}
		if recheckPhoto && (checks < 3 || finishes != 1) {
			t.Error("本人確認の再試行が完了していません", checks, finishes)
		}
		if slow && checks < 2 {
			t.Error("期限前にセッションを再確認していません")
		}
		if relaunch && (!reopened || checks == 0 || finishes != 1 || !active || logouts != 0) {
			t.Error("ログアウトせずに再起動したときの本人確認を検証できません")
		}
		if retryPhoto && (len(photoIDs) != 2 || photoIDs[0] != photoIDs[1]) {
			t.Error("原本の再取得が一致しません", len(photoIDs))
		}
		if reads == 0 {
			t.Error("本人確認後に記録を取得していません")
		}
		if (name == "testOwnerLogout" || name == "testOwnerReadBack") && active {
			t.Error("ログアウト未完了")
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != addr || r.Header.Get("X-Kavalan-Client") != "ios" || r.Method == "POST" && r.Header.Get("Origin") != "http://"+addr {
			w.WriteHeader(403)
			return
		}
		c, _ := r.Cookie(cookie)
		valid := c != nil && c.Value == "active" && active && time.Now().Before(ends)
		if retryLogout && logouts == 1 && r.URL.Path != "/v1/logout" {
			t.Error("ログアウト再試行前に通信がありました", r.URL.Path)
		}
		switch r.URL.Path {
		case "/v1/session":
			if relaunch && active && c == nil && time.Now().Before(ends) {
				reopened = true
			}
			if !valid {
				w.WriteHeader(401)
				return
			}
			checks++
			if recheckPhoto && checks == 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if slow && checks > 1 {
				// 残り時間より長く再確認の応答を待たせる。
				select {
				case <-r.Context().Done():
				case <-time.After(11 * time.Second):
					w.WriteHeader(503)
				}
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]int64{"RemainingMS": time.Until(ends).Milliseconds()})
		case "/v1/login/start":
			if valid {
				conflicts++
				w.WriteHeader(http.StatusConflict)
				return
			}
			started = true
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: "trial", Path: "/", HttpOnly: true})
			_ = json.NewEncoder(w).Encode(map[string]string{"Nonce": nonce})
		case "/v1/mock-account":
			var input struct{ Nonce, Account string }
			if !started || json.NewDecoder(r.Body).Decode(&input) != nil || input.Nonce != nonce {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte(input.Account))
		case "/v1/login/finish":
			finishes++
			var account string
			ok := started && c != nil && c.Value == "trial" && json.NewDecoder(r.Body).Decode(&account) == nil && account == "owner"
			started = false
			if !ok {
				w.WriteHeader(401)
				return
			}
			active = true
			ends = time.Now().Add(time.Hour)
			if slow {
				ends = time.Now().Add(33 * time.Second)
			}
			if name == "testOwnerPhotoExpiry" {
				ends = time.Now().Add(20 * time.Second)
			}
			sessionCookie := &http.Cookie{Name: cookie, Value: "active", Path: "/", HttpOnly: true}
			if relaunch {
				sessionCookie.MaxAge = 3600
			}
			http.SetCookie(w, sessionCookie)
			if retry {
				// Cookieは受信できたが、アプリで完了を確認できなかった場合。
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(204)
		case "/v1/logout":
			if !valid {
				w.WriteHeader(401)
				return
			}
			logouts++
			if retryLogout && logouts == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			active = false
			http.SetCookie(w, &http.Cookie{Name: cookie, Path: "/", MaxAge: -1})
			w.WriteHeader(204)
		default:
			if name == "testOwnerInputExpiry" && r.URL.Path == "/v1/day" && r.Method == "POST" {
				expiredSaves++
				active = false
				valid = false
			}
			if !valid {
				active = false
				w.Header().Set("X-Kavalan-Session", "required")
				w.WriteHeader(401)
				return
			}
			if retryPhoto && r.URL.Path == "/v1/day" && r.URL.Query().Get("photo") != "" {
				photoIDs = append(photoIDs, r.URL.Query().Get("photo"))
				if len(photoIDs) == 1 {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
			}
			if retry && checks == 0 {
				t.Error("本人確認の前に記録を要求しました")
			}
			if r.URL.Path == "/v1/day" && strings.HasPrefix(r.URL.RawQuery, "date=") {
				reads++
				if name == "testOwnerDayCancel" {
					date := r.URL.Query().Get("date")
					if original == "" {
						original = date
					}
					if date != original {
						selected = date
					}
				}
			}
			if name == "testOwnerDayCancel" && r.URL.Path == "/v1/day" && r.Method == "POST" {
				writes++
				before, e := book.Day(selected)
				if e != nil || before.Revision != 0 || before.Grams != 0 || len(before.Photos) != 0 {
					t.Error("中止時に記録が残っています")
				}
			}
			if name == "testOwnerSourceTask" {
				switch r.URL.Path {
				case "/v1/day/task":
					writes++
				case "/v1/day/task-options":
					lists++
				case "/v1/day/confirm", "/v1/day/resume", "/v1/day/preview":
					t.Error("元タスクの選択中に予定を送信しました")
					w.WriteHeader(403)
					return
				}
			}
			if name == "testOwnerCandidates" {
				switch r.URL.Path {
				case "/v1/day/lines", "/v1/day/task-line":
					if r.Header.Get("X-Kavalan-Plan") != "" {
						t.Error("unexpected remote route")
					}
					if r.URL.Path == "/v1/day/lines" {
						lines++
					} else {
						tasks++
					}
				case "/v1/day/extract", "/v1/day/task-extract", "/v1/day/confirm", "/v1/day/task", "/v1/day/preview":
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(403)
					return
				}
			}
			if name == "testOwnerMicrosoftDisconnect" && strings.HasPrefix(r.URL.Path, "/v1/day/") {
				switch r.URL.Path {
				case "/v1/day/pending":
					w.Write([]byte(`{"Plans":0,"Tasks":0}`))
				case "/v1/day/calendar-access", "/v1/day/task-access":
					w.WriteHeader(403)
				case "/v1/day/destinations":
					w.Header().Set("X-Kavalan-Microsoft", "read")
					row := map[string]string{"Name": "Outlook", "Read": "読み取り可", "Target": "指定先と一致", "Permission": "許可なし"}
					if disconnected {
						row["Read"] = "未確認"
						row["Target"] = "未確認"
					}
					json.NewEncoder(w).Encode(map[string]any{"Configured": !disconnected, "Calendar": row, "ToDo": row})
				case "/v1/day/microsoft/disconnect":
					if disconnected || r.Method != "POST" {
						t.Error("unexpected disconnect")
					}
					disconnected = true
					w.WriteHeader(204)
				default:
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(403)
				}
				return
			}
			if name == "testOwnerStoredHistory" && strings.HasPrefix(r.URL.Path, "/v1/day/") {
				switch r.URL.Path {
				case "/v1/day/pending":
					_, _ = w.Write([]byte(`{"Plans":1,"Tasks":0}`))
					return
				case "/v1/day/history", "/v1/day/destinations":
				case "/v1/day/calendar-access", "/v1/day/task-access":
					w.WriteHeader(404)
					return
				default:
					t.Error("unexpected operation", r.URL.Path)
					w.WriteHeader(403)
					return
				}
			}
			if name == "testOwnerCalendar" {
				switch r.URL.Path {
				case "/v1/day/confirm":
					writes++
					recorded := httptest.NewRecorder()
					next.ServeHTTP(recorded, r)
					if recorded.Code != 200 || !strings.Contains(recorded.Body.String(), `"Outcome":"confirmed"`) {
						t.Error("fixture event failed", recorded.Code)
					}
					w.WriteHeader(503)
					return
				case "/v1/day/history":
					lists++
					// 通信途絶直後、未照合だった時点の表示を再現する。
					recorded := httptest.NewRecorder()
					next.ServeHTTP(recorded, r)
					_, _ = w.Write(bytes.Replace(recorded.Body.Bytes(), []byte(`"Outcome":"confirmed"`), []byte(`"Outcome":"unknown"`), 1))
					return
				case "/v1/day/resume":
					t.Error("照合だけの操作で再送を要求しました")
				case "/v1/day/check":
					count++
				}
			}
			if name == "testOwnerTaskHistory" {
				switch r.URL.Path {
				case "/v1/day/task":
					writes++
					recorded := httptest.NewRecorder()
					next.ServeHTTP(recorded, r)
					if recorded.Code != 200 || !strings.Contains(recorded.Body.String(), `"Outcome":"confirmed"`) {
						t.Error("fixture write failed", recorded.Code)
					}
					w.WriteHeader(503)
					return
				case "/v1/day/task-history":
					lists++
					// 別端末で確定する前の履歴を表示し、再操作時はサーバーの最新状態を使う。
					recorded := httptest.NewRecorder()
					next.ServeHTTP(recorded, r)
					_, _ = w.Write(bytes.Replace(recorded.Body.Bytes(), []byte(`"Outcome":"confirmed"`), []byte(`"Outcome":"failed"`), 1))
					return
				case "/v1/day/task-retry":
					count++
				}
			}
			if name == "testOwnerResume" || stale {
				const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				const fresh = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
				version := book.Snapshot().Version
				switch r.URL.Path {
				case "/v1/plan":
					_ = json.NewEncoder(w).Encode(map[string]bool{"Enabled": true, "Connected": true})
					return
				case "/v1/consult/sessions":
					lists++
					if stale && lists > 1 {
						_ = json.NewEncoder(w).Encode([]string{})
						return
					}
					_ = json.NewEncoder(w).Encode([]map[string]any{{"ThreadID": id, "Revision": 3, "Version": version, "Title": "試算の続き", "ExpiresAt": time.Now().Add(time.Hour).UTC()}})
					return
				case "/v1/threads":
					_ = json.NewEncoder(w).Encode(map[string]string{"ThreadID": fresh})
					return
				case "/v1/consult/chat":
					var in struct {
						ThreadID, ExpectedVersion, Question string
						Revision                            int
					}
					count++
					if json.NewDecoder(r.Body).Decode(&in) != nil || r.Header.Get("X-Kavalan-Plan") != "chatgpt" || r.Header.Get("X-Kavalan-Simulator") != "" || in.ExpectedVersion != version || in.Question == "" || count > 2 || count == 1 && (in.ThreadID != id || in.Revision != 3) || count == 2 && (in.ThreadID != fresh || in.Revision != 0) {
						t.Error("invalid owner continuation")
						w.WriteHeader(409)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"Text": fmt.Sprintf("回答%d", count), "Revision": in.Revision + 1, "Version": version})
					return
				}
			}
			next.ServeHTTP(w, r)
		}
	})
}
