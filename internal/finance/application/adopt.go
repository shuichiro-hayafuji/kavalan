package application

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type Choice struct {
	ThreadID, Version, OperationID string
	Revision                       uint64
	Number                         int // 本人が選んだ案の番号。先頭を1とする。
}

// Authorize は同じ操作の再送だけを現行版の検査より先に返す。
func (c Choice) Authorize(actor Authority, current string, occupied bool, prior *Choice) (replay bool, err error) {
	if actor != Owner {
		return false, ErrUnauthorized
	}
	if c.OperationID == "" || len(c.OperationID) > 128 || c.ThreadID == "" || c.Version == "" || c.Revision == 0 || c.Number <= 0 {
		return false, domain.ErrChange
	}
	if occupied {
		return false, ErrConflict
	}
	if prior != nil {
		if *prior != c {
			return false, ErrConflict
		}
		return true, nil
	}
	if current != c.Version {
		return false, ErrStale
	}
	return false, nil
}

// CheckAnswer は本人が見ていた回答だけを採用対象にする。
func (c Choice) CheckAnswer(version string, revision uint64, active bool) error {
	if !active || version != c.Version || revision != c.Revision {
		return ErrStale
	}
	return nil
}
