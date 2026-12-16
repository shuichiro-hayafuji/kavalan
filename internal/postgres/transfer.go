package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var ErrMismatch = errors.New("移行先の内容が一致しません")

// Transfer は所有者の新規作成または完全一致する再実行だけを許す。
func (l *Ledger) Transfer(ctx context.Context, copyAndCheck func(*TransferTarget) error) error {
	return pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL SERIALIZABLE"); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM owners WHERE id=$1)", l.owner).Scan(&exists); err != nil {
			return err
		}
		return copyAndCheck(&TransferTarget{Ledger: &Ledger{pool: tx, owner: l.owner}, existing: exists})
	})
}

type TransferTarget struct {
	*Ledger
	existing bool
}

func (t *TransferTarget) Append(ctx context.Context, n int, op string, data, photo []byte) (bool, error) {
	if !t.existing {
		ok, err := t.Ledger.Append(ctx, n, op, data, photo)
		if err != nil || !ok {
			return ok, err
		}
	}
	var equal bool
	err := t.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM records LEFT JOIN record_photos USING(owner_id,revision)
 WHERE owner_id=$1 AND revision=$2 AND coalesce(operation_id,'')=$3 AND payload=$4::jsonb
 AND original IS NOT DISTINCT FROM $5::bytea)`, t.owner, n, op, data, photo).Scan(&equal)
	if err != nil {
		return false, err
	}
	if !equal {
		return false, ErrMismatch
	}
	return true, nil
}

func (t *TransferTarget) CopyQueue(ctx context.Context, data []byte) error {
	if !t.existing {
		ok, err := t.WriteQueue(ctx, 0, data)
		if err != nil {
			return err
		}
		if !ok {
			return ErrMismatch
		}
	}
	var equal bool
	if err := t.pool.QueryRow(ctx, "SELECT queue_data IS NOT DISTINCT FROM $2::jsonb FROM owners WHERE id=$1", t.owner, data).Scan(&equal); err != nil {
		return err
	}
	if !equal {
		return ErrMismatch
	}
	return nil
}
