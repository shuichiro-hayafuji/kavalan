//go:build ownerchecks && postgreschecks

package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

// 本人用の使い捨てDBと復元先で、同じ署名付き要求を照合する。
func TestSeedWeeklyDrill(t *testing.T) { weeklyDrill(t, true) }
func TestReadWeeklyDrill(t *testing.T) { weeklyDrill(t, false) }
func weeklyDrill(t *testing.T, seedWeekly bool) {
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=kavalan dbname=kavalan sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	subject := identity.Owner{Subject: "only-fixture", Host: "owner.example.invalid", WebClient: "123-web.apps.googleusercontent.com", IOSClient: "123-ios.apps.googleusercontent.com"}
	h, err := protected(ctx, pool, subject)
	if err != nil {
		t.Fatal(err)
	}
	gateway, sign, err := identity.TestSessions(subject, h)
	if err != nil {
		t.Fatal(err)
	}
	login := func(client, presenter string) func(string, string, int) string {
		var cookie *http.Cookie
		send := func(path, body string, want int) string {
			t.Helper()
			method := "POST"
			if body == "" {
				method = "GET"
			}
			req := httptest.NewRequest(method, "https://"+subject.Host+"/v1/"+path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Kavalan-Client", client)
			req.Header.Set("X-Forwarded-Proto", "https")
			req.Header.Set("Origin", "https://"+subject.Host)
			if cookie != nil {
				req.AddCookie(cookie)
			}
			w := httptest.NewRecorder()
			gateway.ServeHTTP(w, req)
			for _, c := range w.Result().Cookies() {
				cookie = c
			}
			if w.Code != want {
				t.Fatalf("%s %s status %d want %d", client, path, w.Code, want)
			}
			return w.Body.String()
		}
		send("day/preferences", "{}", 401)
		var start struct{ Nonce string }
		if json.Unmarshal([]byte(send("login/start", "{}", 200)), &start) != nil || start.Nonce == "" {
			t.Fatal("challenge")
		}
		token, err := sign(start.Nonce, subject.Subject, presenter)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(token)
		send("login/finish", string(raw), 204)
		return send
	}
	web := login("web", subject.WebClient)
	ios := login("ios", subject.IOSClient)
	const review = `{"Date":"2032-04-05"}`
	const preferences = `{"Preferences":{"Revision":%d,"Rules":[{"Title":"読書","Start":"2032-04-05","Mode":"medium"},{"Title":"読書","Start":"2032-04-05","End":"2032-04-10","Mode":"pause"}]}}`
	const trial = `{"Day":{"Date":"%s","Free":[{"Start":480,"End":540}],"Activities":[{"Title":"読書","Minutes":30,"Priority":"medium"}]}}`
	in := application.ChoiceInput{Input: dayplan.WeekInput{Start: "2032-04-05", Title: "読書", Desired: 3, Minutes: 30, Free: 90}}
	encode := func(v any) string {
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	read := func(data string, v any) {
		if e := json.Unmarshal([]byte(data), v); e != nil {
			t.Fatal(e)
		}
	}
	var prefs dayplan.Preferences
	read(web("day/preferences", "{}", 200), &prefs)
	var initial application.View
	read(ios("week/review", review, 200), &initial)
	if seedWeekly {
		if initial.Reflection != "" || len(prefs.Rules) > 0 || !strings.Contains(web("cashflow", "", 200), "見本の口座") {
			t.Fatal("expected empty week")
		}
		web("day/save-preferences", fmt.Sprintf(preferences, prefs.Revision), 200)
		ios("week/reflection", fmt.Sprintf(`{"Date":"2032-04-05","Revision":%d,"OperationID":"memo-drill","Reflection":"架空の週"}`, initial.Revision), 200)
		var view application.ChoiceView
		read(web("week/propose", encode(in), 200), &view)
		if view.Advice == nil || view.Advice.Suggested != 1 {
			t.Fatal("week estimate")
		}
		decision := in
		decision.Digest = view.Digest
		decision.Revision = view.Revision
		decision.Action = "accept"
		decision.Count = 1
		decision.Reason = "架空の理由"
		ios("week/choose", encode(decision), 200)
	}
	// バックアップ時点で送信前だったタスクは、復元後に再送せず照合を待つ。
	ownerID, err := subject.LedgerID()
	if err != nil {
		t.Fatal(err)
	}
	queue, err := msgraph.OpenStoredQueue(postgres.NewLedger(pool, ownerID))
	if err != nil {
		t.Fatal(err)
	}
	const key = "restore-drill-task"
	want := msgraph.Unknown
	if seedWeekly {
		want = msgraph.Unchecked
		if err := queue.Confirm(msgraph.Batch{Key: key, Kind: msgraph.Task, TargetID: "tasks", Entries: []msgraph.Entry{{OperationID: "restore-drill-entry", Title: "架空の確認"}}}); err != nil {
			t.Fatal(err)
		}
	}
	reports, err := queue.Reports()
	if err != nil || len(reports[key].Writes) != 1 || reports[key].Writes[0].Outcome != want {
		t.Fatal("復元前後の送信状態が一致しません", err)
	}
	snapshot := func() string {
		var value string
		if e := pool.QueryRow(ctx, `SELECT encode(sha256(convert_to(to_jsonb(o)::text || (SELECT count(*)::text FROM records), 'UTF8')),'hex') FROM owners o`).Scan(&value); e != nil {
			t.Fatal(e)
		}
		return value
	}
	before := snapshot()
	compare := func(send func(string, string, int) string) string {
		digest := sha256.New()
		for _, q := range [][2]string{{"cashflow", ""}, {"day/preferences", "{}"}, {"week/review", review}, {"week/choices", encode(in)}, {"week/propose", encode(in)}, {"day/trial", fmt.Sprintf(trial, "2032-04-11")}} {
			raw := send(q[0], q[1], 200)
			if q[0] == "week/review" && !strings.Contains(raw, "架空の週") {
				t.Fatal("memo")
			}
			if q[0] == "week/choices" && !strings.Contains(raw, "架空の理由") {
				t.Fatal("history")
			}
			if q[0] == "week/propose" {
				var result application.ChoiceView
				read(raw, &result)
				if result.Advice == nil || result.Advice.Paused != 6 || result.Advice.Suggested != 1 {
					t.Fatal("pause")
				}
			}
			fmt.Fprintln(digest, raw)
		}
		send("day/trial", fmt.Sprintf(trial, "2032-04-10"), 412)
		return fmt.Sprintf("%x", digest.Sum(nil))
	}
	result := compare(web)
	if result != compare(ios) || before != snapshot() {
		t.Fatal("試算による書き込みか端末の不一致")
	}
	fmt.Println("WEEKLY", result)
}
