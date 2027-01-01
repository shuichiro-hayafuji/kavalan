//go:build localstack && postgreschecks

package main

import (
	"context"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
)

type journeyPlan struct{}

func (journeyPlan) Grant() uint64 { return 1 }
func (journeyPlan) Next(ctx context.Context, grant uint64, turn consult.Turn) (string, error) {
	if grant != 1 {
		return "", consult.ErrUnauthorized
	}
	return (&fixturePlan{active: true}).Next(ctx, grant, turn)
}

// TestJourneyServer は使い捨てのCompose環境専用。外部との接続だけを模擬する。
func TestJourneyServer(t *testing.T) {
	mode := os.Getenv("KAVALAN_TRIAL")
	db := "postgres"
	if mode == "restore" {
		db = "restored"
	} else if mode != "empty" && mode != "device" {
		t.Fatal("isolated trial only")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=postgres dbname="+db+" sslmode=disable pool_max_conns=4")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if mode == "empty" || mode == "device" {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		err = postgres.Migrate(ctx, conn.Conn())
		conn.Release()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner := identity.Owner{Subject: "owner", Host: "owner.example.invalid", IOSClient: "123-ios.apps.googleusercontent.com", WebClient: "123-web.apps.googleusercontent.com"}
	_, graph, targets := msgraph.NewDemo()
	// 最初の予定を登録した直後に応答を失い、本人用画面から照合する。
	graph.InterruptDemo()
	link := newGraphLink(graphAccess{graph: graph, targets: targets, scopes: []string{"Calendars.ReadWrite", "Tasks.ReadWrite"}, taskOptions: true})
	if mode == "restore" {
		transport := &microsoftFixture{}
		flow, sign, e := identity.TestMicrosoft(owner, transport)
		if e != nil {
			t.Fatal(e)
		}
		transport.sign = sign
		link.binding = graphBinding{subject: "owner", targets: targets, flow: flow, transport: transport, taskOptions: true}
	}
	services := connections{plan: fixtureConnection(journeyPlan{}), graph: link}
	if mode == "device" {
		id, e := owner.LedgerID()
		if e != nil {
			t.Fatal(e)
		}
		const start, end = "2031-03-15", "2031-04-14"
		_, e = consult.OpenStoredBook(ctx, postgres.NewLedger(pool, id), &consult.Snapshot{Version: "trial", Opening: 900, Anchor: 15, Start: start, End: end, Budgets: []consult.Budget{{ID: "food", Category: "食費", Start: start, End: end, Mode: "daily", Limit: 300}}})
		if e != nil {
			t.Fatal(e)
		}
		var devices sync.Map
		services.plan = func(session *identity.PlanSession) ownerPlan {
			device, _ := devices.LoadOrStore(session, plan.NewDeviceTrial())
			return device.(*plan.DeviceTrial)
		}
	}
	h, err := ownerAPI(ctx, pool, owner, services)
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:19443"
	auth, err := identity.LocalAccounts(host, h, false)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Header.Get("X-Forwarded-Proto") != "https" || r.Method != "GET" && r.Header.Get("Origin") != "https://"+host {
			w.WriteHeader(403)
			return
		}
		auth.ServeHTTP(w, r)
	})
	server := http.Server{Addr: ":8080", Handler: mux, ReadTimeout: 10 * time.Second, WriteTimeout: 50 * time.Second}
	t.Fatal(server.ListenAndServe())
}
