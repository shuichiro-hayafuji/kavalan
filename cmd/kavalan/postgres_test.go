//go:build postgreschecks

package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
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
	if _, err = conn.Exec(ctx, `GRANT SELECT ON ALL TABLES IN SCHEMA owner_app TO kavalan;
 GRANT INSERT(id) ON owners TO kavalan;
 GRANT INSERT ON records,record_photos TO kavalan;
 GRANT UPDATE(queue_revision,queue_data) ON owners TO kavalan;
 GRANT INSERT,UPDATE,DELETE ON consultations TO kavalan;`); err != nil {
		t.Fatal(err)
	}
	conn.Release()
	h, err := protected(ctx, pool, fixture)
	if err != nil {
		t.Fatal(err)
	}
	send := func(path, body string, status int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/v1/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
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
	h, err = protected(ctx, pool, fixture)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(send("health?date=2032-02-13", "", 200), `"Grams":54000`) {
		t.Fatal("not restored")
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
