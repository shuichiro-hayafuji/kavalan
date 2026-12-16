package consult

import "strings"

// pendingFacts は本人が直接補える予定だけを元のIDで返す。
type pendingFacts struct {
	ForecastWindow
	AsOf string
	Rows []RowReview
}

func (s Snapshot) pendingFacts() pendingFacts {
	p := pendingFacts{ForecastWindow: s.Window(), AsOf: s.AsOf, Rows: []RowReview{}}
	for _, f := range s.Facts {
		if !s.editablePending(f) {
			continue
		}
		evidence := s.Evidence[f.ID]
		if evidence.Source == "" {
			evidence.Source = "本人の入力"
		}
		p.Rows = append(p.Rows, RowReview{PendingKey: s.pendingKey(f), Before: &f, Status: "updated", Candidate: Candidate{Fact: f, Evidence: evidence}})
	}
	return p
}

// PendingSummary は未確認の予定を更新する画面と同じ対象を重複なく数える。
type PendingSummary struct {
	MissingDate, MissingAmount, MissingBoth, Awaiting int
}

func (s Snapshot) pendingSummary() *PendingSummary {
	var summary PendingSummary
	for _, f := range s.Facts {
		if !s.editablePending(f) {
			continue
		}
		switch pendingKind(f) {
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

func (s Snapshot) editablePending(f Fact) bool {
	return s.roomUnknown(f) && !managedID(f.ID) && !strings.HasPrefix(f.ID, "csv/")
}

// 本人用の内訳と更新候補を同じ版で照合する。更新権限の判定には使わない。
func (s Snapshot) pendingKey(f Fact) string {
	if !s.editablePending(f) {
		return ""
	}
	return sum([]byte("pending\x00" + s.Version + "\x00" + f.ID))
}

// 未確認の入出金を、直接編集できるかどうかとは独立に分類する。
func pendingKind(f Fact) string {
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
