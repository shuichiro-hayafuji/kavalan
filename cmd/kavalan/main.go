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

	"github.com/shuichiro-hayafuji/kavalan/internal/identity"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/onboarding"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
	"github.com/shuichiro-hayafuji/kavalan/internal/unixhttp"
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
	// 本人識別子などの重複を後の値で上書きしない。項目名は大小文字も照合する。
	fields := map[string]*string{
		"Host": &o.Host, "Subject": &o.Subject, "WebClient": &o.WebClient, "IOSClient": &o.IOSClient,
	}
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return identity.Owner{}, identity.ErrDenied
	}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] == nil || d.Decode(fields[name]) != nil {
			return identity.Owner{}, identity.ErrDenied
		}
		delete(fields, name)
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') || len(fields) != 0 || d.Decode(new(any)) != io.EOF {
		return identity.Owner{}, identity.ErrDenied
	}
	if _, err = o.LedgerID(); err != nil {
		return identity.Owner{}, err
	}
	return o, nil
}

// ownerPlan は本人の契約枠だけを対象とする。各推論でも接続の有効性を照合する。
type ownerPlan interface {
	// Grant は未接続なら0、再認可のたびに異なる世代を返す。
	Grant() uint64
	// Next は指定した世代の認可だけを使う。
	Next(context.Context, uint64, consult.Turn) (string, error)
}

type connections struct {
	plan  func(*identity.PlanSession) ownerPlan
	graph *graphLink
}

func (s connections) planFor(ctx context.Context) ownerPlan {
	session := identity.CurrentPlanSession(ctx)
	if session == nil || s.plan == nil {
		return nil
	}
	return s.plan(session)
}

type graphAccess struct {
	graph       *msgraph.Client
	targets     msgraph.Check
	scopes      []string
	taskOptions bool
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

// checkClient はビルド済みのiOSアプリから抽出した公開設定だけを照合する。
// 本人識別子はサーバーの設定ファイルから外に出さない。
func checkClient(path string, r io.Reader) bool {
	o, err := config(path)
	if err != nil {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(r, 4097))
	var fields []string
	return err == nil && len(data) <= 4096 && json.Unmarshal(data, &fields) == nil &&
		len(fields) == 3 && fields[0] == "https://"+o.Host && fields[1] == o.WebClient && fields[2] == o.IOSClient
}

func main() {
	if len(os.Args) > 1 {
		if len(os.Args) != 3 || os.Args[1] != "check-client" || !checkClient(os.Args[2], os.Stdin) {
			log.Fatal("アプリとサーバーの接続設定を確認できません")
		}
		return
	}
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
