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
	Reader
	Remove(context.Context, int) dayplan.State
}

type Reader interface {
	Reconcile(context.Context, int, string) (string, dayplan.State)
}

func reconcile(ctx context.Context, p *dayplan.Progress, i int, reader Reader) {
	p.ID, p.Detail = reader.Reconcile(ctx, i, p.ID)
	if p.Detail == dayplan.Confirmed {
		p.Outcome = dayplan.Confirmed
	}
}

// CheckUnknown は登録結果が不明な項目だけを読み戻す。送信・削除の権限を必要としない。
func CheckUnknown(ctx context.Context, writes []dayplan.Progress, reader Reader, save func() error) error {
	for i := range writes {
		if writes[i].Outcome != dayplan.Unknown {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		before := writes[i]
		reconcile(ctx, &writes[i], i, reader)
		if writes[i] != before {
			if err := save(); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

// Resume は登録前に結果不明を保存する。応答消失後は照合だけを行う。
func Resume(ctx context.Context, writes []dayplan.Progress, deletes []dayplan.State, ops Delivery, save func() error) error {
	if len(writes) == 0 {
		return errors.New("確定した登録対象がありません")
	}
	complete := true
	var previous []int
	for i := range writes {
		p := &writes[i]
		if p.Finished() {
			if p.Outcome == dayplan.Confirmed {
				previous = append(previous, i)
			}
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		switch {
		case p.Outcome == dayplan.Unknown:
			reconcile(ctx, p, i, ops)
		case ops.Expired(i):
			*p = dayplan.Progress{Outcome: dayplan.Skipped, Detail: dayplan.Skipped}
		default:
			prior := *p
			*p = dayplan.Progress{Outcome: dayplan.Unknown, Detail: dayplan.Unknown}
			if err := save(); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				// 通信開始前の取消だけは未送信と分かる。再開時に照合待ちのまま残さない。
				*p = prior
				return errors.Join(err, save())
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
		// 削除を持ち越した場合は、前回までに確認した予定の変更や取消を調べる。
		for _, index := range previous {
			p := &writes[index]
			id, status := ops.Reconcile(ctx, index, p.ID)
			if status != dayplan.Confirmed || id != p.ID || id == "" {
				if status == dayplan.Confirmed {
					status = dayplan.Mismatch
				}
				p.Outcome, p.Detail = dayplan.Unknown, status
				return save()
			}
		}
		previous = nil
		if err := ctx.Err(); err != nil {
			return err
		}
		deletes[i] = dayplan.Unknown
		if err := save(); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			// 通信開始前の取消だけは未送信と分かる。再開時に照合待ちのまま残さない。
			deletes[i] = state
			return errors.Join(err, save())
		}
		deletes[i] = ops.Remove(ctx, i)
		if err := save(); err != nil {
			return err
		}
	}
	return nil
}
