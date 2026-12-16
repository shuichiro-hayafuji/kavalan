// Command kavalan は本人専用のPostgreSQL API。模擬認証や外部への登録処理を含めない。
package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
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
	dayapi "github.com/shuichiro-hayafuji/kavalan/internal/msgraph/httpapi"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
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

// ownerPlan は本人の契約枠だけを対象とする。各推論でも接続の有効性を照合する。
type ownerPlan interface {
	Connected() bool
	Next(context.Context, consult.Turn) (string, error)
}

type connections struct {
	plan    ownerPlan
	graph   *msgraph.Client
	targets msgraph.Check
}

func records(b *consult.Book, q *msgraph.Queue, queueErr error, services connections) http.Handler {
	plan := services.plan
	read := func() ([]dayplan.RecordedDay, error) {
		if queueErr != nil {
			return nil, queueErr
		}
		return q.RecordedDays()
	}
	plans := func(date string) (consult.ScheduleSummary, error) {
		if queueErr != nil {
			return consult.ScheduleSummary{}, queueErr
		}
		return q.ScheduleSummary(date)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/setup", func(w http.ResponseWriter, r *http.Request) {
		onboarding.Reply(w, onboarding.Status{Ready: true, Persistent: true})
	})
	mux.HandleFunc("POST /v1/setup", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusConflict) })
	mux.HandleFunc("GET /v1/plan", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct{ Enabled, Connected bool }{plan != nil, plan != nil && plan.Connected()})
	})
	mux.HandleFunc("POST /v1/facts/suggest", httpapi.Suggest(b))
	mux.HandleFunc("POST /v1/facts/lines", httpapi.Lines(b, nil))
	week := weekly.Handler(b, read)
	mux.HandleFunc("POST /v1/week/review", week)
	mux.HandleFunc("POST /v1/week/reflection", week)
	// 外部カレンダーへの接続にかかわらず、本人の選択と理由はローカルに保存する。
	choices := weekly.ChoiceHandler(b, q)
	for _, name := range []string{"categories", "choices", "propose", "choose", "rule"} {
		mux.HandleFunc("POST /v1/week/"+name, func(w http.ResponseWriter, r *http.Request) {
			if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if queueErr != nil || q == nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			choices.ServeHTTP(w, r)
		})
	}
	resolve := func(*http.Request, bool) (*consult.Book, error) { return b, nil }
	app := consult.App(resolve, nil)
	mux.Handle("/v1/", app)
	trial := dayapi.Trial(q, b.ActivityBudgets)
	mux.HandleFunc("POST /v1/day/trial", func(w http.ResponseWriter, r *http.Request) {
		if queueErr != nil || q == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		trial.ServeHTTP(w, r)
	})
	prefs := dayapi.Preferences(q)
	for _, name := range []string{"preferences", "save-preferences"} {
		mux.HandleFunc("POST /v1/day/"+name, func(w http.ResponseWriter, r *http.Request) {
			if queueErr != nil || q == nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			prefs.ServeHTTP(w, r)
		})
	}
	if services.graph != nil && queueErr == nil {
		days := dayapi.Handler(b.ActivityBudgets, q, services.graph, services.targets, nil)
		mux.Handle("POST /v1/day", app)
		mux.HandleFunc("POST /v1/day/", func(w http.ResponseWriter, r *http.Request) {
			if len(r.Header.Values("X-Kavalan-Plan")) > 0 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			days.ServeHTTP(w, r)
		})
	}
	if plan != nil {
		mux.HandleFunc("GET /v1/consult/sessions", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !plan.Connected() {
				w.WriteHeader(http.StatusConflict)
				return
			}
			cards, err := b.RecentSessions(r.Context())
			if err != nil && err != consult.ErrStale {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if !plan.Connected() || err == consult.ErrStale {
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(cards)
		})
		chat := consult.AppWithRecords(resolve, func(ctx context.Context, t consult.Turn) (string, error) {
			if !plan.Connected() {
				return "", consult.ErrUnauthorized
			}
			answer, err := plan.Next(ctx, t)
			// 最後の応答でも、連携が切れていれば会話に保存しない。
			if !plan.Connected() {
				return "", consult.ErrUnauthorized
			}
			return answer, err
		}, plans, read)
		mux.HandleFunc("POST /v1/consult/chat", func(w http.ResponseWriter, r *http.Request) {
			choice := r.Header.Values("X-Kavalan-Plan")
			if len(choice) != 1 || choice[0] != "chatgpt" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if !plan.Connected() {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			chat.ServeHTTP(w, r)
		})
	}
	return mux
}

// 本人用APIでは、相談の回答順を確認できない永続化先を使わない。
var _ consult.PhotoReader = (*postgres.Ledger)(nil)
var _ consult.SessionStore = (*postgres.Ledger)(nil)

func protected(ctx context.Context, pool *pgxpool.Pool, o identity.Owner) (http.Handler, error) {
	return ownerAPI(ctx, pool, o, connections{})
}

// 配布時は契約枠への接続条件が確定するまで外部の推論先を設定しない。
func ownerAPI(ctx context.Context, pool *pgxpool.Pool, o identity.Owner, services connections) (http.Handler, error) {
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
		return records(b, q, err, services)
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
	if err := unixhttp.Serve(stop, "/run/kavalan/api.sock", h); err != nil {
		log.Fatal("APIの起動または停止に失敗しました")
	}
}
