package application

import (
	"context"
	"errors"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

// Delivery は確定した一組の操作を対象にする。位置は確認時の順序に対応する。
type Delivery interface {
	Expired(int) bool
	Create(context.Context, int) dayplan.Result
	Reconcile(context.Context, int, string) (string, dayplan.State)
	Remove(context.Context, int) dayplan.State
}

// Resume は登録前に結果不明を保存する。応答消失後は照合だけを行う。
func Resume(ctx context.Context, writes []dayplan.Progress, deletes []dayplan.State, ops Delivery, save func() error) error {
	if len(writes) == 0 {
		return errors.New("確定した登録対象がありません")
	}
	complete := true
	for i := range writes {
		p := &writes[i]
		if p.Finished() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		switch {
		case p.Outcome == dayplan.Unknown:
			p.ID, p.Detail = ops.Reconcile(ctx, i, p.ID)
			if p.Detail == dayplan.Confirmed {
				p.Outcome = dayplan.Confirmed
			}
		case ops.Expired(i):
			*p = dayplan.Progress{Outcome: dayplan.Skipped, Detail: dayplan.Skipped}
		default:
			*p = dayplan.Progress{Outcome: dayplan.Unknown, Detail: dayplan.Unknown}
			if err := save(); err != nil {
				return err
			}
			*p = dayplan.AfterWrite(ops.Create(ctx, i))
		}
		if err := save(); err != nil {
			return err
		}
		complete = complete && p.Finished()
	}
	if !complete {
		return nil
	}
	for i, state := range deletes {
		if state == dayplan.Confirmed {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		deletes[i] = dayplan.Unknown
		if err := save(); err != nil {
			return err
		}
		deletes[i] = ops.Remove(ctx, i)
		if err := save(); err != nil {
			return err
		}
	}
	return nil
}
