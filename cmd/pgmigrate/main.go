// Command pgmigrate は専用DBの管理者がAPIの起動前に実行する。
package main

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
)

func run(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, "host=/var/run/postgresql user=postgres dbname=kavalan sslmode=disable")
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err = postgres.Migrate(ctx, conn); err != nil {
		return err
	}
	return postgres.GrantAPI(ctx, conn)
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if run(ctx) != nil {
		log.Fatal("DBの移行または権限設定に失敗しました")
	}
}
