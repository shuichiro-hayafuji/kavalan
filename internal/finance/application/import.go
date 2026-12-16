package application

import "errors"

var (
	ErrCandidate    = errors.New("取込候補を確認してください")
	ErrConflict     = errors.New("操作IDが別の内容で使われました")
	ErrStale        = errors.New("基準版が更新されました")
	ErrUnauthorized = errors.New("認証が必要です")
	ErrLimit        = errors.New("追加照会の上限に達しました")
)

// Authority は呼び出し元の認証結果から渡す。入力された明細やモデルの応答からは受け取らない。
type Authority uint8

const (
	ReadOnly Authority = iota
	Owner
)

type Confirmation struct{ ID, Version, OperationID string }

// Pending は一人分の候補を預かる。呼び出し側は確定の検査から保存まで同じロックを保持する。
type Pending[T any] map[string]T

func (p *Pending[T]) Stage(id string, v T) error {
	if len(*p) >= 32 {
		return ErrLimit
	}
	if id == "" {
		return ErrCandidate
	}
	if _, exists := (*p)[id]; exists {
		return ErrConflict
	}
	if *p == nil {
		*p = make(Pending[T])
	}
	(*p)[id] = v
	return nil
}
func (p Pending[T]) Discard(id string) { delete(p, id) }

// Resolve は保存済みの応答を再送する場合だけ、現在の版との照合を省く。
func (p Pending[T]) Resolve(actor Authority, cmd Confirmation, current string, occupied bool, prior *Confirmation) (value T, replay bool, err error) {
	if actor != Owner {
		return value, false, ErrUnauthorized
	}
	if cmd.ID == "" || cmd.OperationID == "" || len(cmd.OperationID) > 128 {
		return value, false, ErrCandidate
	}
	if occupied {
		return value, false, ErrConflict
	}
	if prior != nil {
		if cmd != *prior {
			return value, false, ErrConflict
		}
		return value, true, nil
	}
	if cmd.Version != current {
		return value, false, ErrStale
	}
	value, ok := p[cmd.ID]
	if !ok {
		return value, false, ErrCandidate
	}
	return value, false, nil
}
