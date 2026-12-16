// Command kavalan は本人専用のPostgreSQL API。模擬認証や外部への登録処理を含めない。
package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/input/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly"
)

func config(path string) (identity.Owner, error) {
	var o identity.Owner
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || (info.Mode().Perm() != 0400 && info.Mode().Perm() != 0600) || info.Size() > 4096 {
		return o, identity.ErrDenied
	}
	f, err := os.Open(path)
	if err != nil {
		return o, identity.ErrDenied
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) || info.Mode() != current.Mode() || info.Size() != current.Size() {
		return o, identity.ErrDenied
	}
	d := json.NewDecoder(io.LimitReader(f, 4097))
	d.DisallowUnknownFields()
	if d.Decode(&o) != nil || d.Decode(new(any)) != io.EOF {
		return identity.Owner{}, identity.ErrDenied
	}
	if _, err = o.LedgerID(); err != nil {
		return identity.Owner{}, err
	}
	return o, nil
}

func records(b *consult.Book, read weekly.ReadPlans) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		onboarding.Reply(w, onboarding.Status{Ready: true, Persistent: true})
	})
	mux.HandleFunc("POST /v1/setup", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusConflict) })
	mux.HandleFunc("GET /v1/plan", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"Enabled":false}`)
	})
	mux.HandleFunc("POST /v1/facts/suggest", httpapi.Suggest(b))
	mux.HandleFunc("POST /v1/facts/lines", httpapi.Lines(b, nil))
	week := weekly.Handler(b, read)
	mux.HandleFunc("POST /v1/week/review", week)
	mux.HandleFunc("POST /v1/week/reflection", week)
	mux.Handle("/v1/", consult.App(func(*http.Request, bool) (*consult.Book, error) { return b, nil }, nil))
	return mux
}

func protected(ctx context.Context, pool *pgxpool.Pool, o identity.Owner) (http.Handler, error) {
	id, err := o.LedgerID()
	if err != nil {
		return nil, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	err = postgres.CheckSchema(ctx, conn.Conn())
	conn.Release()
	if err != nil {
		return nil, err
	}
	var exists, other bool
	if err = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM owners WHERE id=$1), EXISTS(SELECT 1 FROM owners WHERE id<>$1)", id).Scan(&exists, &other); err != nil {
		return nil, err
	}
	if other {
		return nil, identity.ErrDenied
	}
	store := postgres.NewLedger(pool, id)
	open := func(ctx context.Context, s *consult.Snapshot) (*consult.Book, error) {
		return consult.OpenStoredBook(ctx, store, s)
	}
	active := func(b *consult.Book) http.Handler {
		q, err := msgraph.OpenStoredQueue(store)
		return records(b, func() ([]dayplan.RecordedDay, error) {
			if err != nil {
				return nil, err
			}
			return q.RecordedDays()
		})
	}
	if !exists {
		return onboarding.Handler(http.NewServeMux(), true, open, active), nil
	}
	b, err := open(ctx, nil)
	if err != nil {
		return nil, err
	}
	return active(b), nil
}

func server(o identity.Owner, app http.Handler) (http.Handler, error) {
	auth, err := o.Sessions(app)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/v1/", auth.BehindProxy)
	return mux, nil
}

func main() {
	o, err := config("/run/secrets/owner.json")
	if err != nil {
		log.Fatal("本人設定を確認できません")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, "host=/var/run/postgresql user=kavalan dbname=kavalan pool_max_conns=4 sslmode=disable")
	if err != nil {
		log.Fatal("DBの接続設定を確認できません")
	}
	defer pool.Close()
	app, err := protected(ctx, pool, o)
	if err != nil {
		log.Fatal("台帳の所有者またはDBの移行履歴を確認できません")
	}
	h, err := server(o, app)
	if err != nil {
		log.Fatal("本人確認を開始できません")
	}
	cancel()
	stop, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer release()
	if err := serve(stop, "/run/kavalan/api.sock", h); err != nil {
		log.Fatal("APIの起動または停止に失敗しました")
	}
}

func serve(ctx context.Context, path string, h http.Handler) error {
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(path, 0660); err != nil {
		return err
	}
	srv := http.Server{Handler: h, ReadTimeout: 15 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 55*time.Second)
		defer cancel()
		if err := srv.Shutdown(drain); err != nil {
			return err
		}
		if err := <-done; err != http.ErrServerClosed {
			return err
		}
		return nil
	}
}
