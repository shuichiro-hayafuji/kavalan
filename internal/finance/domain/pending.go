package domain

import "strings"

func (w Window) EditablePending(e Entry) bool {
	return w.Unknown(e) && !ManagedID(e.ID) && !strings.HasPrefix(e.ID, "csv/")
}

// PendingSummary は未確認の予定を更新する画面と同じ対象を重複なく数える。
type PendingSummary struct {
	MissingDate, MissingAmount, MissingBoth, Awaiting int
}

func (w Window) PendingSummary(entries []Entry) *PendingSummary {
	var summary PendingSummary
	for _, f := range entries {
		if !w.EditablePending(f) {
			continue
		}
		switch PendingKind(f.Fact) {
		case "both":
			summary.MissingBoth++
		case "date":
			summary.MissingDate++
		case "amount":
			summary.MissingAmount++
		case "awaiting":
			summary.Awaiting++
		}
	}
	if summary == (PendingSummary{}) {
		return nil
	}
	return &summary
}

// 未確認の入出金を、直接編集できるかどうかとは独立に分類する。
func PendingKind(f Fact) string {
	switch {
	case f.Date == "" && f.Yen == nil:
		return "both"
	case f.Date == "":
		return "date"
	case f.Yen == nil:
		return "amount"
	default:
		return "awaiting"
	}
}
