//go:build postgreschecks

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
)

func TestOwnerDatabase(t *testing.T) {
	ctx := t.Context()
	const dsn = "host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable"
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA owner_app; CREATE ROLE kavalan LOGIN; GRANT USAGE ON SCHEMA owner_app TO kavalan"); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=kavalan dbname=postgres sslmode=disable search_path=owner_app")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := protected(ctx, pool, fixture); err == nil {
		t.Fatal("unprepared schema")
	}
	conn, err := admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, "SET search_path TO owner_app"); err != nil {
		t.Fatal(err)
	}
	if err := postgres.Migrate(ctx, conn.Conn()); err != nil {
		t.Fatal(err)
	}
	if err = postgres.GrantAPI(ctx, conn.Conn()); err != nil {
		t.Fatal(err)
	}
	conn.Release()
	h, err := protected(ctx, pool, fixture)
	if err != nil {
		t.Fatal(err)
	}
	gateway, sign, err := identity.TestSessions(fixture, h)
	if err != nil {
		t.Fatal(err)
	}
	client := "ios"
	route := ""
	cookies := map[string]*http.Cookie{}
	send := func(path, body string, status int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "https://"+fixture.Host+"/v1/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		req.Header.Set("X-Kavalan-Client", client)
		if route != "" {
			req.Header.Set("X-Kavalan-Plan", route)
		}
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Origin", "https://"+fixture.Host)
		if c := cookies[client]; c != nil {
			req.AddCookie(c)
		}
		gateway.ServeHTTP(w, req)
		for _, c := range w.Result().Cookies() {
			cookies[client] = c
		}
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
	login := func(subject, presenter string, status int) {
		t.Helper()
		var challenge struct{ Nonce string }
		if json.Unmarshal([]byte(send("login/start", "{}", 200)), &challenge) != nil || challenge.Nonce == "" {
			t.Fatal("challenge")
		}
		token, err := sign(challenge.Nonce, subject, presenter)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(token)
		send("login/finish", string(raw), status)
	}
	send("setup", "", 401)
	send("week/choose", "{}", 401)
	login("other", fixture.IOSClient, 401)
	send("week/choose", "{}", 401)
	send("setup", "", 401)
	login(fixture.Subject, fixture.WebClient, 401)
	send("setup", "", 401)
	login(fixture.Subject, fixture.IOSClient, 204)
	send("cashflow", "", 409)
	var preview onboarding.Status
	raw := send("setup", `{"Balance":{"AsOf":"2032-02-13T12:00:00+09:00","Yen":0,"Source":"fixture"}}`, 200)
	if json.Unmarshal([]byte(raw), &preview) != nil || preview.ReviewID == "" || preview.Ready {
		t.Fatal("review")
	}
	send("setup", `{"ReviewID":"incorrect"}`, 409)
	send("cashflow", "", 409)
	confirm := `{"ReviewID":"` + preview.ReviewID + `"}`
	send("setup", confirm, 200)
	send("setup", confirm, 409)
	send("day", `{"OperationID":"test","Date":"2032-02-13","Grams":54000}`, 200)
	before := send("cashflow", "", 200)
	previous := cookies[client]
	send("logout", "{}", 204)
	cookies[client] = previous
	send("cashflow", "", 401)
	client = "web"
	send("cashflow", "", 401)
	login(fixture.Subject, fixture.WebClient, 204)
	if before != send("cashflow", "", 200) {
		t.Fatal("different ledger after web login")
	}
	const lines = `{"Text":"2月18日に交通費を700円支払い\n\n2月20日の給与は額面1000円"}`
	var choices consult.Groups
	if json.Unmarshal([]byte(send("facts/lines", lines, 200)), &choices) != nil || len(choices.Groups) != 2 || len(choices.Groups[0].Choices) != 1 || choices.Groups[1].Line != 3 || choices.Groups[1].Problem == "" || len(choices.Groups[1].Choices) > 0 {
		t.Fatal("unexpected suggestions")
	}
	var single consult.Suggested
	if json.Unmarshal([]byte(send("facts/suggest", `{"Text":"2月18日に交通費を700円支払い"}`, 200)), &single) != nil || len(single.Rows) != 1 {
		t.Fatal("unexpected single")
	}
	for _, row := range []consult.RowReview{choices.Groups[0].Choices[0], single.Rows[0]} {
		f := row.Candidate.Fact
		if row.Candidate.Select || f.Date != "2032-02-18" || f.Yen == nil || *f.Yen != -700 || f.Confidence != "estimated" {
			t.Fatal("candidate")
		}
	}
	send("facts/extract", lines, 404)
	if before != send("cashflow", "", 200) {
		t.Fatal("suggestion changed ledger")
	}
	const review = `{"Date":"2032-02-13","Detail":"weight"}`
	const note = `{"Date":"2032-02-13","OperationID":"reflection-test","Reflection":"first","Revision":1}`
	send("week/reflection", `{"Date":"2032-02-13","OperationID":"before-weight","Reflection":"old"}`, 409)
	send("week/reflection", note, 200)
	send("week/reflection", note, 200)
	send("week/reflection", `{"Date":"2032-02-13","OperationID":"stale","Reflection":"second"}`, 409)
	send("week/reflection", `{"Date":"2032-02-13","OperationID":"change","Reflection":"second","Revision":2}`, 200)
	saved := send("week/review", review, 200)
	var v weekly.View
	if json.Unmarshal([]byte(saved), &v) != nil || v.Reflection != "second" || v.Revision != 3 || v.Weights != 1 || v.Average != 54000 || v.Planned != 0 {
		t.Fatal("week summary", v)
	}
	checkClientRotation := func() {
		t.Helper()
		// 旧設定で両端末から開いた後、本人を変えずに接続設定だけを更新する。
		client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
		if saved != send("week/review", review, 200) {
			t.Fatal("更新前の端末間で記録が一致しません")
		}
		updated := fixture
		updated.WebClient = "123-new-web.apps.googleusercontent.com"
		updated.IOSClient = "123-new-ios.apps.googleusercontent.com"
		app, err := protected(ctx, pool, updated)
		if err != nil {
			t.Fatal(err)
		}
		next, issue, err := identity.TestClientSessions(updated, app)
		if err != nil {
			t.Fatal(err)
		}
		gateway = next
		for _, device := range []string{"web", "ios"} {
			client = device
			send("cashflow", "", 401)
			old, current := fixture.WebClient, updated.WebClient
			if device == "ios" {
				old, current = fixture.IOSClient, updated.IOSClient
			}
			for _, tc := range []struct {
				subject, audience, presenter string
				status                       int
			}{
				{updated.Subject, fixture.WebClient, current, 401},
				{updated.Subject, updated.WebClient, old, 401},
				{"other", updated.WebClient, current, 401},
				{updated.Subject, updated.WebClient, current, 204},
			} {
				var challenge struct{ Nonce, WebClient string }
				if json.Unmarshal([]byte(send("login/start", "{}", 200)), &challenge) != nil || challenge.Nonce == "" ||
					(device == "web" && challenge.WebClient != updated.WebClient) || (device == "ios" && challenge.WebClient != "") {
					t.Fatal("ログイン開始時のクライアント設定が異なります")
				}
				token, err := issue(challenge.Nonce, tc.subject, tc.audience, tc.presenter)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := json.Marshal(token)
				send("login/finish", string(body), tc.status)
				if tc.status == 401 {
					send("cashflow", "", 401)
				}
			}
			if before != send("cashflow", "", 200) || saved != send("week/review", review, 200) {
				t.Fatal("更新後の台帳または週次記録が異なります")
			}
		}
		client = "web"
		send("logout", "{}", 204)
		send("cashflow", "", 401)
		client = "ios"
		if before != send("cashflow", "", 200) {
			t.Fatal("別端末のセッションが失われました")
		}
		client = "web"
		t.Log("ClientRotation: both clients reopened the same ledger")
	}
	checkClientRotation()
	h, err = protected(ctx, pool, fixture)
	if err != nil {
		t.Fatal(err)
	}
	gateway, sign, err = identity.TestSessions(fixture, h)
	if err != nil {
		t.Fatal(err)
	}
	send("cashflow", "", 401)
	client = "ios"
	login(fixture.Subject, fixture.IOSClient, 204)
	if before != send("cashflow", "", 200) {
		t.Fatal("different ledger after iOS re-login")
	}
	if !strings.Contains(send("health?date=2032-02-13", "", 200), `"Grams":54000`) {
		t.Fatal("not restored")
	}
	if saved != send("week/review", review, 200) {
		t.Fatal("changed on restart")
	}
	send("week/reflection", `{"Date":"2032-02-13","OperationID":"change","Reflection":"second","Revision":2}`, 200)
	if saved != send("week/review", review, 200) {
		t.Fatal("changed on replay")
	}
	checkOwnerWeekChoices(t, send, &route, func(target string) {
		h, e := protected(ctx, pool, fixture)
		if e != nil {
			t.Fatal(e)
		}
		gateway, sign, err = identity.TestSessions(fixture, h)
		if err != nil {
			t.Fatal(err)
		}
		client = target
		send("week/choices", "{}", 401)
		send("day/preferences", "{}", 401)
		send("day/trial", "{}", 401)
		send("day/destinations", "{}", 401)
		send("day/save-preferences", "{}", 401)
		presenter := fixture.WebClient
		if client == "ios" {
			presenter = fixture.IOSClient
		}
		login(fixture.Subject, presenter, 204)
	})
	if before != send("cashflow", "", 200) || saved != send("week/review", review, 200) {
		t.Fatal("翌週案が家計か予定を変更しました")
	}
	var noExternal bool
	if e := pool.QueryRow(ctx, `SELECT queue_data->'Batches'='{}'::jsonb AND coalesce(queue_data->'Days','null'::jsonb) IN ('null'::jsonb,'{}'::jsonb) FROM owners`).Scan(&noExternal); e != nil || !noExternal {
		t.Fatal("外部登録の要求が作られました", e)
	}
	const chat = "consult/chat"
	if !strings.Contains(send("plan", "", 200), `"Enabled":false`) {
		t.Fatal("provider enabled")
	}
	route = "chatgpt"
	send(chat, `{"Question":"test"}`, 404)
	const sessions = "consult/sessions"
	send(sessions, "", 404)
	send("day/confirm", "{}", 404)
	plan := &fixturePlan{}
	_, graph, targets := msgraph.NewDemo()
	restart := func() {
		t.Helper()
		h, err := ownerAPI(ctx, pool, fixture, connections{plan: fixtureConnection(plan), graph: newGraphLink(graphAccess{graph: graph, targets: targets, scopes: []string{"Calendars.ReadWrite", "Tasks.ReadWrite"}})})
		if err != nil {
			t.Fatal(err)
		}
		gateway, sign, err = identity.TestSessions(fixture, h)
		if err != nil {
			t.Fatal(err)
		}
	}
	restart()
	send("plan", "", 401)
	send(sessions, "", 401)
	login(fixture.Subject, fixture.IOSClient, 204)
	if !strings.Contains(send("plan", "", 200), `"Connected":false`) {
		t.Fatal("not linked")
	}
	start := func() string {
		t.Helper()
		var v struct{ ThreadID string }
		if json.Unmarshal([]byte(send("threads", "{}", 200)), &v) != nil || v.ThreadID == "" {
			t.Fatal("thread")
		}
		return v.ThreadID
	}
	thread := start()
	ask := func(rev int, q string, code int) consult.Reply {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"ThreadID": thread, "Question": q, "Revision": rev})
		raw := send(chat, string(data), code)
		var r consult.Reply
		if code == 200 && (json.Unmarshal([]byte(raw), &r) != nil || r.Revision != uint64(rev+1)) {
			t.Fatal("reply", raw)
		}
		return r
	}
	const question = "2032-02-13の予定を教えて"
	ask(0, question, 401)
	send(sessions, "", 409)
	plan.active = true
	route = ""
	ask(0, question, 409)
	route = "paid"
	ask(0, question, 409)
	route = "chatgpt"
	plan.expire = true
	ask(0, question, 401)
	if len(plan.turns) != 1 || plan.active {
		t.Fatal("expired between reads")
	}
	plan.active = true
	if !strings.Contains(send("plan", "", 200), `"Connected":true`) {
		t.Fatal("reconnect")
	}
	result := ask(0, question, 200)
	if len(plan.turns) != 3 || len(result.Sources) != 1 || result.Sources[0].Title != "予定" || !strings.Contains(result.Sources[0].Detail, "外部カレンダーは未照会") || len(plan.turns[2].History) != 1 {
		t.Fatal("schedule read")
	}
	restart()
	client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	send(sessions+"?owner=other", "", 400)
	var cards []struct {
		ThreadID, Version, Title string
		Revision                 uint64
	}
	rawList := send(sessions, "", 200)
	if json.Unmarshal([]byte(rawList), &cards) != nil || len(cards) != 1 || cards[0].ThreadID != thread || cards[0].Revision != 1 || cards[0].Version != result.Version || cards[0].Title != "日別記録の照会" || strings.Contains(rawList, "private-answer") {
		t.Fatal("session list")
	}
	thread = cards[0].ThreadID
	ask(0, "old", 409)
	r := ask(1, "続けて", 200)
	last := plan.turns[len(plan.turns)-1]
	if r.PreviousCount != 1 || len(last.Previous) != 1 || strings.Contains(last.Previous[0], "private-answer") || strings.Contains(last.Previous[0], question) {
		t.Fatal("day data retained")
	}
	thread = start()
	plan.answer = func(consult.Turn) string { return `{"Answer":"体重は99 kgです。"}` }
	const unread = "2032-02-13の体重"
	missing := ask(0, unread, 200)
	if len(missing.Sources) != 0 || !strings.Contains(missing.Text, "体重は未照会") || strings.Contains(missing.Text, "99 kg") {
		t.Fatal("未照会の体重を表示")
	}
	plan.answer = nil
	restart()
	client = "ios"
	login(fixture.Subject, fixture.IOSClient, 204)
	ask(1, "今月の家計を確認", 200)
	last = plan.turns[len(plan.turns)-1]
	if len(last.Previous) != 1 || strings.Contains(last.Previous[0], unread) || strings.Contains(last.Previous[0], "99 kg") {
		t.Fatal("別端末に未照会の質問や回答を引き継いだ")
	}
	client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	thread = start()
	ask(0, "別件", 200)
	if len(plan.turns[len(plan.turns)-1].Previous) != 0 {
		t.Fatal("history leaked")
	}
	if before != send("cashflow", "", 200) {
		t.Fatal("consult changed ledger")
	}
	checkExpenseContinuation(t, send, restart, login, &client, plan)
	route = ""
	const day = `{"Day":{"Date":"2032-02-13","Free":[{"Start":480,"End":540}],"Activities":[{"Title":"private-meeting","Minutes":30,"Priority":"medium"}]}}`
	var draft struct {
		Key     string
		Preview msgraph.Preview
	}
	if json.Unmarshal([]byte(send("day/preview", day, 200)), &draft) != nil || draft.Key == "" || draft.Preview.Digest == "" {
		t.Fatal("preview")
	}
	body := `{"Key":"` + draft.Key + `","Digest":"` + draft.Preview.Digest + `"}`
	send("day/resume", body, 409)
	send("day/resume", strings.TrimSuffix(body, "}")+`,"DeleteIDs":["other"]}`, 400)
	send("day/confirm", strings.Replace(body, draft.Preview.Digest, "other", 1), 409)
	send("day/task-options", "{}", 403)
	route = "chatgpt"
	send("day/confirm", body, 403)
	route = ""
	if strings.TrimSpace(send("day/history", "{}", 200)) != "{}" {
		t.Fatal("early write")
	}
	savedDay := send("day/confirm", body, 200)
	var days map[string]msgraph.DayStatus
	if json.Unmarshal([]byte(savedDay), &days) != nil || len(days) != 1 || len(days[draft.Key].Events.Writes) != 1 || days[draft.Key].Events.Writes[0].Outcome != msgraph.Confirmed {
		t.Fatal("confirm")
	}
	restart()
	client = "ios"
	send("day/resume", body, 401)
	login(fixture.Subject, fixture.IOSClient, 204)
	route = "chatgpt"
	send("day/resume", body, 403)
	thread = start()
	summary := ask(0, question, 200)
	last = plan.turns[len(plan.turns)-1]
	if len(summary.Sources) != 1 || !strings.Contains(summary.Sources[0].Detail, "計画1件") || len(last.History) != 1 || strings.Contains(last.History[0].Result, "private-meeting") {
		t.Fatal("schedule disclosure")
	}
	route = ""
	send("day/resume", strings.Replace(body, draft.Preview.Digest, "other", 1), 409)
	if send("day/resume", body, 200) != savedDay || send("day/history", "{}", 200) != savedDay {
		t.Fatal("different schedule on retry")
	}
	checkDailyUse(t, send, restart, login, &client, &route, draft.Key)
	// 応答の取得中に本人がログアウトした場合、その後の照会と回答の保存を止める。
	route = "chatgpt"
	thread = start()
	activeTurns := len(plan.turns)
	plan.onNext = func() { send("logout", "{}", 204) }
	ask(0, question, 401)
	if len(plan.turns) != activeTurns+1 {
		t.Fatal("continued after logout")
	}
	client = "ios"
	if strings.Contains(send(sessions, "", 200), thread) {
		t.Fatal("stored interrupted answer")
	}
	ask(0, question, 200)
	if !strings.Contains(send(sessions, "", 200), thread) {
		t.Fatal("other session stopped")
	}
	client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	thread = start()
	ask(0, question, 200)
	// 相談中の最後のモデル応答で連携が切れても、確定済みの会話だけを引き継ぐ。
	for _, target := range []string{"ios", "web"} {
		// 最初はWebからiPhoneへ、次は逆方向に引き継ぐ。
		thread = start()
		first := ask(0, question, 200)
		previous := len(plan.turns)
		plan.expireAnswer = true
		ask(1, question, 401)
		if plan.active || plan.expireAnswer || len(plan.turns) != previous+2 {
			t.Fatal("unexpected calls after disconnect", len(plan.turns)-previous)
		}
		send(sessions, "", 409)
		ask(1, question, 401)
		if len(plan.turns) != previous+2 {
			t.Fatal("retried while disconnected")
		}
		send("cashflow", "", 200)
		restart()
		client = target
		presenter := fixture.WebClient
		if client == "ios" {
			presenter = fixture.IOSClient
		}
		login(fixture.Subject, presenter, 204)
		plan.active = true
		cards = nil
		if err := json.Unmarshal([]byte(send(sessions, "", 200)), &cards); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, card := range cards {
			if card.ThreadID == thread {
				found = true
				if card.Revision != first.Revision || card.Version != first.Version {
					t.Fatal("partial reply persisted")
				}
			}
		}
		if !found {
			t.Fatal("lost previous reply")
		}
		resumed := ask(1, question, 200)
		if resumed.PreviousCount != 1 {
			t.Fatal("history after reconnect")
		}
	}
	// 予定の照会後に枠が切れても、未完了の質問で履歴や有効期限を更新しない。
	for _, target := range []string{"ios", "web"} {
		thread = start()
		ask(0, "週末の過ごし方を相談したい", 200)
		saved := func() string {
			t.Helper()
			var row string
			if err := pool.QueryRow(ctx, "SELECT to_jsonb(c)::text FROM consultations c WHERE thread_id=$1", thread).Scan(&row); err != nil {
				t.Fatal(err)
			}
			return row
		}
		before, calls := saved(), len(plan.turns)
		plan.quotaAnswer = true
		ask(1, question, 429)
		if plan.quotaAnswer || !plan.active || len(plan.turns) != calls+2 || saved() != before {
			t.Fatal("quota after schedule read", target)
		}
		restart()
		client = target
		presenter := fixture.WebClient
		if client == "ios" {
			presenter = fixture.IOSClient
		}
		login(fixture.Subject, presenter, 204)
		if saved() != before || len(plan.turns) != calls+2 {
			t.Fatal("unexpected replay on restart")
		}
		resumed := ask(1, "続けて", 200)
		last := plan.turns[len(plan.turns)-1]
		if resumed.PreviousCount != 1 || len(last.Previous) != 1 || strings.Contains(last.Previous[0], question) || len(last.History) != 0 || len(plan.turns) != calls+3 {
			t.Fatal("incomplete question after quota", target)
		}
	}
	// 応答中に再認可が済んでいても、以前の認可で取得した結果は保存しない。
	thread = start()
	oldCalls := len(plan.turns)
	plan.onNext = func() { plan.generation++ }
	ask(0, question, 401)
	if len(plan.turns) != oldCalls+1 || strings.Contains(send(sessions, "", 200), thread) {
		t.Fatal("relinked during inference")
	}
	ask(0, question, 200)
	// AIとの接続がなくても、本人は記録を追加できる。
	plan.active = false
	var current struct{ Revision int }
	if err := json.Unmarshal([]byte(send("day?date=2032-02-21", "", 200)), &current); err != nil {
		t.Fatal(err)
	}
	bodyWeight, err := json.Marshal(consult.DayChange{OperationID: "offline-weight", Date: "2032-02-21", Grams: 52300, Revision: current.Revision})
	if err != nil {
		t.Fatal(err)
	}
	send("day", string(bodyWeight), 200)
	if !strings.Contains(send("day?date=2032-02-21", "", 200), `"Grams":52300`) {
		t.Fatal("offline write")
	}
	plan.active = true
	client = "ios"
	login(fixture.Subject, fixture.IOSClient, 204)
	checkBudgetHandoff(t, send, plan, func() {
		client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
	}, func() {
		restart()
		client = "web"
		login(fixture.Subject, fixture.WebClient, 204)
	})
	reconnectChat := func(id, want string, turn int) {
		restart()
		if client == "web" {
			client = "ios"
			login(fixture.Subject, fixture.IOSClient, 204)
		} else {
			client = "web"
			login(fixture.Subject, fixture.WebClient, 204)
		}
		var data string
		if e := pool.QueryRow(ctx, "SELECT context_data::text FROM consultations WHERE thread_id=$1 AND turn=$2", id, turn).Scan(&data); e != nil || strings.Contains(data, "777円") || !strings.Contains(data, want) {
			t.Fatal("保存した回答と確認状況", e)
		}
	}
	checkOwnerQueries(t, send, plan, func(id, want string) { reconnectChat(id, want, 1) })
	route = ""
	restart()
	client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	checkOwnerIntake(t, send, func() {
		restart()
		client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
	}, func() {
		restart()
		client = "web"
		login(fixture.Subject, fixture.WebClient, 204)
	})
	route = "chatgpt"
	checkOwnerPolicies(t, send, plan, func() {
		restart()
		client = "web"
		login(fixture.Subject, fixture.WebClient, 204)
	})
	checkWeeklyHandoff(t, send, plan, &route, func() {
		restart()
		client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
	})
	route = ""
	checkPayOccurrence(t, send, func() {
		restart()
		client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
	}, func() {
		restart()
		client = "web"
		login(fixture.Subject, fixture.WebClient, 204)
	})
	route = "chatgpt"
	checkStopHandoff(t, send, func() {
		restart()
		client = "ios"
		login(fixture.Subject, fixture.IOSClient, 204)
	}, func() {
		restart()
		client = "web"
		login(fixture.Subject, fixture.WebClient, 204)
	})
	checkInvoiceHandoff(t, send, plan, reconnectChat)
	checkDeadlineHandoff(t, send, plan, reconnectChat)
	route = ""
	connectDevice := func(device string) {
		restart()
		client = device
		if client == "ios" {
			login(fixture.Subject, fixture.IOSClient, 204)
		} else {
			login(fixture.Subject, fixture.WebClient, 204)
		}
	}
	checkPendingHandoff(t, send, connectDevice)
	checkDraftHandoff(t, send, restart, login, &client)
	checkPaydayHandoff(t, send, connectDevice)
	restartOwner := func(device string, services connections) {
		client = device
		route = ""
		h, e := ownerAPI(ctx, pool, fixture, services)
		if e != nil {
			t.Fatal(e)
		}
		gateway, sign, e = identity.TestSessions(fixture, h)
		if e != nil {
			t.Fatal(e)
		}
		send("plan", "", 401)
		presenter := fixture.IOSClient
		if client == "web" {
			presenter = fixture.WebClient
		}
		login(fixture.Subject, presenter, 204)
	}
	checkPlanLimits(t, send, func(device string, provider ownerPlan) {
		restartOwner(device, connections{plan: fixtureConnection(provider)})
		route = "chatgpt"
	})
	checkDevicePlans(t, send, restartOwner, &client, &route, login)
	checkGraphAccess(t, send, restartOwner, &route)
	checkMicrosoftSession(t, send, restartOwner, &client, &route, login)
	checkStatementHandoff(t, send, restartOwner)
	other := fixture
	other.Subject = "other"
	if _, err = protected(ctx, pool, other); err == nil {
		t.Fatal("other owner")
	}
	if _, err = admin.Exec(ctx, "UPDATE owner_app.schema_migrations SET digest=sha256('changed'::bytea) WHERE version=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = protected(ctx, pool, fixture); err == nil {
		t.Fatal("changed history")
	}
}

// 失効はスキルの実行を挟む2回の呼び出しの間にも起きる。
// 従来の単一接続を使う試験だけで固定の模擬応答を返す。
func fixtureConnection(p ownerPlan) func(*identity.PlanSession) ownerPlan {
	return func(*identity.PlanSession) ownerPlan { return p }
}

type fixturePlan struct {
	quotaAnswer                  bool
	generation                   uint64
	answer                       func(consult.Turn) string
	onNext                       func()
	active, expire, expireAnswer bool
	turns                        []consult.Turn
}

func (f *fixturePlan) Grant() uint64 {
	if !f.active {
		return 0
	}
	return 1 + f.generation
}
func (f *fixturePlan) Next(_ context.Context, grant uint64, t consult.Turn) (string, error) {
	if grant == 0 || grant != f.Grant() {
		return "", consult.ErrUnauthorized
	}
	f.turns = append(f.turns, t)
	if next := f.onNext; next != nil {
		f.onNext = nil
		next()
	}
	if f.expire {
		f.active = false
		f.expire = false
	}
	if f.answer != nil {
		return f.answer(t), nil
	}
	if len(t.DaySkills) > 0 && len(t.History) == 0 {
		op, _ := json.Marshal(map[string]any{"DayRead": t.DaySkills[0]})
		return string(op), nil
	}
	if f.quotaAnswer {
		f.quotaAnswer = false
		return "", consult.ErrQuota
	}
	if f.expireAnswer {
		f.expireAnswer = false
		f.active = false
	}
	return `{"Answer":"private-answer"}`, nil
}

// 同一の相談を端末間で引き継いでも、古い回答自体は確定できない。
func checkExpenseContinuation(t *testing.T, send func(string, string, int) string, restart func(), login func(string, string, int), client *string, plan *fixturePlan) {
	t.Helper()
	encode := func(v any) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	decode := func(raw string, v any) {
		t.Helper()
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			t.Fatal(err)
		}
	}
	var thread struct{ ThreadID string }
	decode(send("threads", "{}", 200), &thread)
	calls := len(plan.turns)
	ask := func(rev int, q string, closing string) consult.Reply {
		t.Helper()
		var r consult.Reply
		decode(send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": q, "Revision": rev}), 200), &r)
		if !r.LocalPreview || len(r.ExpensePlans) != 2 || !strings.Contains(r.Text, "2032-03-03") || !strings.Contains(r.Text, "2032-03-14") || !strings.Contains(r.Text, closing) || r.Revision != uint64(rev+1) {
			t.Fatal("expense", r.Text)
		}
		return r
	}
	first := ask(0, "3月14日まで、3月3日に旅行費900円なら", "0円から-900円")
	restart()
	*client = "ios"
	login(fixture.Subject, fixture.IOSClient, 204)
	prior := ask(1, "700円なら", "0円から-700円")
	if first.Version != prior.Version {
		t.Fatal("unexpected ledger change")
	}
	*client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	var review consult.Review
	value := int64(1100)
	input := consult.Intake{Version: prior.Version, Rows: []consult.Candidate{{Select: true, Evidence: consult.Evidence{Source: "fixture"}, Fact: consult.Fact{ID: "credit", Category: "入金", Date: "2032-02-20", Confidence: "confirmed", Yen: &value}}}}
	decode(send("facts/review", encode(input), 200), &review)
	if review.ID == "" || review.Version != prior.Version {
		t.Fatal("review")
	}
	var updated consult.Imported
	decode(send("facts/confirm", encode(consult.ConfirmImport{ID: review.ID, Version: review.Version, OperationID: "fixture-credit"}), 200), &updated)
	if updated.Version == prior.Version || updated.Count != 1 {
		t.Fatal("import")
	}
	*client = "ios"
	choice := consult.Choice{ThreadID: thread.ThreadID, Revision: prior.Revision, Version: prior.Version, Number: 1, OperationID: "recalculate"}
	send("confirm", encode(choice), 409)
	send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "ExpectedVersion": prior.Version, "Revision": prior.Revision, "Question": "再計算"}), 409)
	afterImport := send("cashflow", "", 200)
	if strings.TrimSpace(send("consult/sessions", "", 200)) != "[]" {
		t.Fatal("stale thread visible")
	}
	var fresh struct {
		ThreadID string
		Reply    consult.Reply
	}
	decode(send("recheck/expense", encode(choice), 200), &fresh)
	if fresh.ThreadID == "" || fresh.ThreadID == thread.ThreadID || fresh.Reply.Version != updated.Version || !fresh.Reply.Rechecked || !strings.Contains(fresh.Reply.Text, "1100円から400円") {
		t.Fatal("recheck", fresh.Reply.Text)
	}
	thread.ThreadID = fresh.ThreadID
	restart()
	*client = "web"
	login(fixture.Subject, fixture.WebClient, 204)
	send("recheck/expense", encode(choice), 409)
	ask(1, "500円なら", "1100円から600円")
	if afterImport != send("cashflow", "", 200) {
		t.Fatal("trial modified ledger")
	}
	if len(plan.turns) != calls {
		t.Fatal("trial sent to provider")
	}
	decode(send("threads", "{}", 200), &thread)
	send("consult/chat", encode(map[string]any{"ThreadID": thread.ThreadID, "Question": "通常の残高"}), 200)
	if len(plan.turns) != calls+1 || plan.turns[calls].ExpenseAvailable || len(plan.turns[calls].Previous) != 0 {
		t.Fatal("expense crossed sessions")
	}
}
