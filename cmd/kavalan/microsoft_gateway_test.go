//go:build ownerchecks && postgreschecks

package main

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
)

func TestMicrosoftGateway(t *testing.T) {
	if os.Getenv("OWNER_GRAPH_FIXTURE") != "isolated" {
		t.Skip("isolated owner environment only")
	}
	o, err := config("/run/secrets/owner.json")
	if err != nil || o.Host != "owner.example.invalid" || o.Subject != "only-fixture" {
		t.Fatal("fixture only")
	}
	pool, err := pgxpool.New(t.Context(), "host=/var/run/postgresql user=kavalan dbname=kavalan pool_max_conns=4 sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	transport := &microsoftFixture{}
	flow, sign, err := identity.TestMicrosoft(o, transport)
	if err != nil {
		t.Fatal(err)
	}
	transport.sign = sign
	_, _, targets := msgraph.NewDemo()
	link := &graphLink{binding: graphBinding{flow: flow, transport: transport, targets: targets, subject: "owner", taskOptions: true}}
	app, err := ownerAPI(t.Context(), pool, o, connections{graph: link})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := server(o, app)
	if err != nil {
		t.Fatal(err)
	}
	if err = unixhttp.Serve(t.Context(), "/run/kavalan/api.sock", handler); err != nil {
		t.Fatal(err)
	}
}
