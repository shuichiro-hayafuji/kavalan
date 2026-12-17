package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

type connection interface {
	Begin(context.Context) (pgx.Tx, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// Ledger は認証済みの所有者一人に固定する。操作ごとの入力から所有者を選ばない。
type Ledger struct {
	pool  connection
	owner string
}

func NewLedger(pool *pgxpool.Pool, owner string) *Ledger {
	return &Ledger{pool: pool, owner: owner}
}

func (l *Ledger) Load(ctx context.Context, visit func(int, string, []byte, []byte) error) error {
	rows, err := l.pool.Query(ctx, `SELECT revision,coalesce(operation_id,''),payload,original FROM records LEFT JOIN record_photos USING(owner_id,revision)
 WHERE owner_id=$1 ORDER BY revision`, l.owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		var op string
		var payload []byte
		// 写真はvisitの間だけ有効。次の行で再利用されるため、ReadPhotoには使わない。
		var photo pgtype.DriverBytes
		if err := rows.Scan(&n, &op, &payload, &photo); err != nil {
			return err
		}
		if err := visit(n, op, payload, photo); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (l *Ledger) ReadPhoto(ctx context.Context, revision int) ([]byte, error) {
	var data []byte
	err := l.pool.QueryRow(ctx, "SELECT original FROM record_photos WHERE owner_id=$1 AND revision=$2", l.owner, revision).Scan(&data)
	return data, err
}

var conflict = errors.New("record conflict")

// 家計と相談は同じ所有者の行で書き込み順を決める。
// ロック待ちが終わった後、次の文で確定済みの最新版を読み取る。
func (l *Ledger) lockOwner(ctx context.Context, tx pgx.Tx) error {
	var one int
	return tx.QueryRow(ctx, "SELECT 1 FROM owners WHERE id=$1 FOR NO KEY UPDATE", l.owner).Scan(&one)
}

// Append は同じ版・操作の競合時に false を返す。最新の状態を読み直してから再送を照合する。
func (l *Ledger) Append(ctx context.Context, revision int, operation string, data, photo []byte) (bool, error) {
	return l.appendRecord(ctx, revision, operation, data, photo, nil)
}

// AppendAdoption は相談の更新と同じ所有者ロックを取得してから、回答を再照合する。
func (l *Ledger) AppendAdoption(ctx context.Context, revision int, c application.Choice, data []byte) (bool, error) {
	if c.Revision == 0 {
		return false, nil
	}
	return l.appendRecord(ctx, revision, c.OperationID, data, nil, &c)
}

func (l *Ledger) appendRecord(ctx context.Context, revision int, operation string, data, photo []byte, choice *application.Choice) (bool, error) {
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		if revision == 1 {
			if _, err := tx.Exec(ctx, "INSERT INTO owners(id) VALUES($1) ON CONFLICT DO NOTHING", l.owner); err != nil {
				return err
			}
		}
		if err := l.lockOwner(ctx, tx); err != nil {
			return err
		}
		if choice != nil {
			valid, err := sessionCurrent(ctx, tx, l.owner, choice.ThreadID, choice.Version, choice.Revision)
			if err != nil {
				return err
			}
			if !valid {
				return conflict
			}
		}
		result, err := tx.Exec(ctx, `INSERT INTO records(owner_id,revision,operation_id,payload)
 VALUES ($1,$2,NULLIF($3,''),$4::jsonb) ON CONFLICT DO NOTHING`, l.owner, revision, operation, data)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return conflict
		}
		if photo != nil {
			if _, err = tx.Exec(ctx, "INSERT INTO record_photos(owner_id,revision,original) VALUES($1,$2,$3)", l.owner, revision, photo); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, conflict) {
		return false, nil
	}
	return err == nil, err
}
