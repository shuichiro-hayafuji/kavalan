package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// LoadSession は現在の家計版で再開できる会話だけを返す。
func (l *Ledger) LoadSession(ctx context.Context, id, version string) (uint64, time.Time, []byte, error) {
	var turn uint64
	var expires time.Time
	var data []byte
	err := l.pool.QueryRow(ctx, `SELECT turn,expires_at,context_data FROM consultations
 WHERE owner_id=$1 AND thread_id=$2 AND book_version=$3 AND expires_at>now()`, l.owner, id, version).Scan(&turn, &expires, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, nil, nil
	}
	return turn, expires, data, err
}

// SaveSession は同じ回答順の上書きと期限切れの復活を防ぐ。
func (l *Ledger) SaveSession(ctx context.Context, id, version string, turn uint64, data []byte) (time.Time, error) {
	var expiry time.Time
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM consultations WHERE owner_id=$1 AND expires_at<=now()", l.owner); err != nil {
			return err
		}
		if turn == 1 {
			return tx.QueryRow(ctx, `INSERT INTO consultations(owner_id,thread_id,book_version,turn,context_data,expires_at)
 VALUES ($1,$2,$3,1,$4,now()+interval '24 hours') ON CONFLICT DO NOTHING RETURNING expires_at`, l.owner, id, version, data).Scan(&expiry)
		}
		return tx.QueryRow(ctx, `UPDATE consultations SET turn=$4,context_data=$5,expires_at=now()+interval '24 hours'
 WHERE owner_id=$1 AND thread_id=$2 AND book_version=$3 AND turn=$4::bigint-1 AND expires_at>now() RETURNING expires_at`, l.owner, id, version, turn, data).Scan(&expiry)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return expiry, err
}

func (l *Ledger) ReadQueue(ctx context.Context) (int64, []byte, error) {
	var revision int64
	var data []byte
	err := l.pool.QueryRow(ctx, "SELECT queue_revision,queue_data FROM owners WHERE id=$1", l.owner).Scan(&revision, &data)
	return revision, data, err
}

// WriteQueue は送信前の「結果不明」を確実にコミットするため、各保存を独立して確定する。
func (l *Ledger) WriteQueue(ctx context.Context, revision int64, data []byte) (bool, error) {
	tag, err := l.pool.Exec(ctx, `UPDATE owners SET queue_data=$3,queue_revision=queue_revision+1 WHERE id=$1 AND queue_revision=$2`, l.owner, revision, data)
	return tag.RowsAffected() == 1, err
}
