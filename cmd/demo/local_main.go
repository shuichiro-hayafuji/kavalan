//go:build localstack

package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/plan"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
)

const localHost = "127.0.0.1:19443"
const localOwner = "00000000-0000-4000-8000-000000000001"

func localAPI(api http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != localHost || r.Header.Get("X-Forwarded-Proto") != "https" || (r.Method != "GET" && r.Header.Get("Origin") != "https://"+localHost) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		api.ServeHTTP(w, r)
	})
}

func startLocal(ctx context.Context, pool *pgxpool.Pool) (http.Handler, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	err = postgres.Migrate(ctx, conn.Conn())
	conn.Release()
	if err != nil {
		return nil, err
	}
	var exists bool
	if err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM owners WHERE id=$1)", localOwner).Scan(&exists); err != nil {
		return nil, err
	}
	var initial *consult.Snapshot
	if !exists {
		zero := int64(0)
		s, err := openingSnapshot(consult.Balance{AsOf: time.Now().In(time.FixedZone("JST", 9*3600)).Format(time.RFC3339), Yen: &zero, Source: "ローカル統合試験"})
		if err != nil {
			return nil, err
		}
		initial = &s
	}
	store := postgres.NewLedger(pool, localOwner)
	b, err := consult.OpenStoredBook(ctx, store, initial)
	if err != nil {
		return nil, err
	}
	q, err := msgraph.OpenStoredQueue(store)
	if err != nil {
		return nil, err
	}
	_, client, targets := msgraph.NewDemo()
	var offline *plan.Connection
	app := offline.Wrap(apiRoutes(b, nil, true, q, client, targets))
	auth, err := identity.LocalAccounts(localHost, app, os.Getenv("LOCAL_SHORT_SESSION") == "1")
	if err != nil {
		return nil, err
	}
	return localAPI(withProbe(auth)), nil
}
func withProbe(auth http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.Handle("/", auth)
	return mux
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable pool_max_conns=4")
	if err != nil {
		log.Fatal("ローカルDB接続を開始できません")
	}
	defer pool.Close()
	handler, err := startLocal(ctx, pool)
	if err != nil {
		log.Fatal("ローカルDBの移行または復元に失敗しました")
	}
	cancel()
	server := http.Server{Addr: ":8080", Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("APIを起動できません")
	}
}
