//go:build darwin || linux

// Package transfer は停止中のローカル記録を照合し、PostgreSQLへ移す。
package transfer

import (
	"bytes"
	"context"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/postgres"
)

type Source struct{ Primary, Backup, Witness, Queue string }

func Copy(ctx context.Context, from Source, to *postgres.Ledger) (consult.RecoveryPoint, error) {
	var point consult.RecoveryPoint
	q, err := msgraph.OpenQueue(from.Queue)
	if err != nil {
		return point, err
	}
	data, err := q.ExportJournal()
	if err != nil {
		return point, err
	}
	err = to.Transfer(ctx, func(target *postgres.TransferTarget) error {
		got, err := consult.TransferLocal(ctx, from.Primary, from.Backup, from.Witness, target)
		if err != nil {
			return err
		}
		if err = target.CopyQueue(ctx, data); err != nil {
			return err
		}
		restored, err := msgraph.OpenStoredQueue(target)
		if err != nil {
			return err
		}
		check, err := restored.ExportJournal()
		if err != nil || !bytes.Equal(data, check) {
			return postgres.ErrMismatch
		}
		latest, err := q.ExportJournal()
		if err != nil || !bytes.Equal(data, latest) {
			return postgres.ErrMismatch
		}
		point = got
		return nil
	})
	if err != nil {
		return consult.RecoveryPoint{}, err
	}
	return point, nil
}
