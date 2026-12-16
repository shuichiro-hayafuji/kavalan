//go:build postgreschecks

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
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
	login("other", fixture.IOSClient, 401)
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
	var choices input.Groups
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
