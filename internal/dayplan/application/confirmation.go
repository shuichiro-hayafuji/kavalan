package application

import (
	"slices"
	"time"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
)

// ConfirmSelection は提案時に本人が確認した削除対象と順序を照合する。
func ConfirmSelection(review dayplan.Review, expected, current string, ids []string) bool {
	return expected != "" && expected == current && review.MatchesDeletion(ids)
}

// Expired は登録の直前にも照合する。タスクは期限を過ぎても未完了として残せる。
func Expired(kind dayplan.Kind, start, now time.Time) bool {
	return kind == dayplan.Event && !now.Before(start)
}

func Pending(writes []dayplan.Progress, deletes []dayplan.State) bool {
	return slices.ContainsFunc(writes, func(p dayplan.Progress) bool { return !p.Finished() }) ||
		slices.ContainsFunc(deletes, func(s dayplan.State) bool { return s != dayplan.Confirmed })
}

// MarkMissed はその日に選んだ項目だけを対象にする。再送は履歴に重ねない。
func MarkMissed(included, previous []string, id string, missed bool) ([]string, bool, error) {
	if id == "" || !slices.Contains(included, id) {
		return nil, false, dayplan.ErrSelection
	}
	i := slices.Index(previous, id)
	if (i >= 0) == missed {
		return previous, false, nil
	}
	next := slices.Clone(previous)
	if missed {
		return append(next, id), true, nil
	}
	return slices.Delete(next, i, i+1), true, nil
}

// RemovalState は読取後に対象・件名・版が一致した場合だけ削除を許す。
func RemovalState(expected, current dayplan.Source, state dayplan.State) dayplan.State {
	if state == dayplan.Missing {
		return dayplan.Confirmed
	}
	if state != dayplan.Ready {
		return state
	}
	if expected != current || expected.TaskID == "" || expected.ListID == "" || expected.Revision == "" {
		return dayplan.Mismatch
	}
	return dayplan.Ready
}
