package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// GrantAPI は移行後に既存のアプリ専用ロールへ必要な操作だけを許可する。
func GrantAPI(ctx context.Context, conn *pgx.Conn) error {
	_, err := conn.Exec(ctx, `GRANT SELECT ON schema_migrations,owners,records,record_photos,consultations TO kavalan;
 GRANT INSERT(id) ON owners TO kavalan;
 GRANT INSERT ON records,record_photos TO kavalan;
 GRANT UPDATE(queue_revision,queue_data) ON owners TO kavalan;
 GRANT INSERT,UPDATE,DELETE ON consultations TO kavalan;`)
	return err
}
