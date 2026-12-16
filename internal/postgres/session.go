package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shuichiro-hayafuji/kavalan/internal/consultation/application"
)

// 体重や週次メモの追記は家計版を変更しない。最後の家計記録を使う。
const latestBook = `(SELECT payload #>> '{State,Version}' FROM records WHERE owner_id=$1 AND NOT (payload ? 'Day')
 ORDER BY revision DESC LIMIT 1)`

// SessionCurrent はキャッシュ済みの会話を使う前にも家計版と回答順を照合する。
func (l *Ledger) SessionCurrent(ctx context.Context, id, version string, turn uint64) (bool, error) {
	return sessionCurrent(ctx, l.pool, l.owner, id, version, turn)
}

func sessionCurrent(ctx context.Context, db connection, owner, id, version string, turn uint64) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT coalesce(`+latestBook+`=$3,false) AND
 ($4::bigint=0 OR EXISTS(SELECT 1 FROM consultations WHERE owner_id=$1 AND thread_id=$2
 AND book_version=$3 AND turn=$4 AND expires_at>statement_timestamp()))`, owner, id, version, turn).Scan(&ok)
	return ok, err
}

// LoadSession は現在の家計版で再開できる会話だけを返す。
func (l *Ledger) LoadSession(ctx context.Context, id, version string) (uint64, time.Time, []byte, error) {
	var turn uint64
	var expires time.Time
	var data []byte
	err := l.pool.QueryRow(ctx, `SELECT turn,expires_at,context_data FROM consultations
 WHERE owner_id=$1 AND thread_id=$2 AND book_version=$3 AND book_version=`+latestBook+` AND expires_at>statement_timestamp()`, l.owner, id, version).Scan(&turn, &expires, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, nil, nil
	}
	return turn, expires, data, err
}

// SaveSession は同じ回答順の上書きと期限切れの復活を防ぐ。
func (l *Ledger) SaveSession(ctx context.Context, id, version string, turn uint64, data []byte) (time.Time, error) {
	var expiry time.Time
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		if err := l.lockOwner(ctx, tx); err != nil {
			return err
		}
		var current bool
		if err := tx.QueryRow(ctx, `SELECT coalesce(`+latestBook+`=$2,false)`, l.owner, version).Scan(&current); err != nil {
			return err
		}
		if !current {
			return pgx.ErrNoRows
		}
		if _, err := tx.Exec(ctx, "DELETE FROM consultations WHERE owner_id=$1 AND expires_at<=statement_timestamp()", l.owner); err != nil {
			return err
		}
		if turn == 1 {
			return tx.QueryRow(ctx, `INSERT INTO consultations(owner_id,thread_id,book_version,turn,context_data,expires_at)
 VALUES ($1,$2,$3,1,$4,statement_timestamp()+interval '24 hours') ON CONFLICT DO NOTHING RETURNING expires_at`, l.owner, id, version, data).Scan(&expiry)
		}
		return tx.QueryRow(ctx, `UPDATE consultations SET turn=$4,context_data=$5,expires_at=statement_timestamp()+interval '24 hours'
 WHERE owner_id=$1 AND thread_id=$2 AND book_version=$3 AND turn=$4::bigint-1 AND expires_at>statement_timestamp() RETURNING expires_at`, l.owner, id, version, turn, data).Scan(&expiry)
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

// RecentSessions は本人の現行版に属する、継続可能な相談だけを返す。
// 次の応答や確定に使える差分は含めない。
func (l *Ledger) RecentSessions(ctx context.Context, version string) ([]application.SessionCard, error) {
	rows, err := l.pool.Query(ctx, `SELECT thread_id,turn,expires_at,context_data->'History'->>-1
 FROM consultations WHERE owner_id=$1 AND book_version=$2 AND book_version=`+latestBook+` AND expires_at>statement_timestamp()
 ORDER BY expires_at DESC,thread_id LIMIT 20`, l.owner, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []application.SessionCard{}
	for rows.Next() {
		var id, raw string
		var turn uint64
		var expires time.Time
		if err := rows.Scan(&id, &turn, &expires, &raw); err != nil {
			return nil, err
		}
		card, err := application.Card(id, version, turn, expires, raw)
		if err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, rows.Err()
}

// WriteQueueAtBook は家計記録の追加と同じ行を先にロックする。
// ロックを得た後の文で最新の家計版と予定の版を同時に照合する。
func (l *Ledger) WriteQueueAtBook(ctx context.Context, revision int64, data []byte, version string) (bool, error) {
	var applied bool
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		if err := l.lockOwner(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE owners SET queue_data=$3,queue_revision=queue_revision+1 WHERE id=$1 AND queue_revision=$2 AND `+latestBook+`=$4`, l.owner, revision, data, version)
		applied = err == nil && tag.RowsAffected() == 1
		return err
	})
	return applied && err == nil, err
}
