// Package postgres はKAVALAN専用DBの構造と保存を扱う。
package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var files embed.FS

var ErrHistory = errors.New("スキーマの履歴と移行ファイルが一致しません")

type migration struct {
	name, sql string
	digest    [32]byte
}

func load(source fs.FS) ([]migration, error) {
	names, err := fs.Glob(source, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, ErrHistory
	}
	var result []migration
	for i, name := range names {
		if !strings.HasPrefix(name, fmt.Sprintf("migrations/%03d_", i+1)) {
			return nil, ErrHistory
		}
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(string(data)) == "" {
			return nil, ErrHistory
		}
		result = append(result, migration{name, string(data), sha256.Sum256(data)})
	}
	return result, nil
}

// Migrate は未適用分と履歴を一括で確定する。既存SQLの書き換えや未来の版は拒否する。
func Migrate(ctx context.Context, conn *pgx.Conn) error {
	steps, err := load(files)
	if err != nil {
		return err
	}
	return apply(ctx, conn, steps)
}

func apply(ctx context.Context, conn *pgx.Conn, steps []migration) error {
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(124704,1)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
 version integer PRIMARY KEY CHECK(version>0),
 name text UNIQUE NOT NULL,
 digest bytea NOT NULL CHECK(octet_length(digest)=32),
 applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		n, err := applied(ctx, tx, steps)
		if err != nil {
			return err
		}
		for i := n; i < len(steps); i++ {
			s := steps[i]
			if _, err := tx.Exec(ctx, s.sql); err != nil {
				return fmt.Errorf("migration %s: %w", s.name, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version,name,digest) VALUES($1,$2,$3)", i+1, s.name, s.digest[:]); err != nil {
				return err
			}
		}
		return nil
	})
}

func applied(ctx context.Context, tx pgx.Tx, steps []migration) (int, error) {
	rows, err := tx.Query(ctx, "SELECT version,name,digest FROM schema_migrations ORDER BY version")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var v int
		var name string
		var digest []byte
		if err := rows.Scan(&v, &name, &digest); err != nil {
			return 0, err
		}
		if v != n+1 || n >= len(steps) || name != steps[n].name || !bytes.Equal(digest, steps[n].digest[:]) {
			return 0, ErrHistory
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	return n, nil
}

// CheckSchema はアプリ用の読み取り権限で移行履歴を照合する。
func CheckSchema(ctx context.Context, conn *pgx.Conn) error {
	steps, err := load(files)
	if err != nil {
		return err
	}
	return pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		n, e := applied(ctx, tx, steps)
		if e != nil {
			return e
		}
		if n != len(steps) {
			return ErrHistory
		}
		return nil
	})
}
