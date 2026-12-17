package consult

import "time"

// 相談を再開するときは、この家計版の確定記録から計算する。
// 表示した残高や控除対象、確定操作に使える案を保存しない。
type stopQuestionState struct {
	Names           []string
	Cutoff          string
	Exclude         bool
	Category, Start string
}

func (v *stopView) question() *stopQuestionState {
	if v == nil || v.result == nil || v.result.Before == nil {
		return nil
	}
	return &stopQuestionState{Names: v.names, Cutoff: v.result.Cutoff, Exclude: v.exclude, Category: v.room.Category, Start: v.room.Start}
}

func (q *stopQuestionState) restore(s Snapshot, allocation *AllocationRequest) (*stopView, error) {
	if q == nil {
		return nil, nil
	}
	selection, err := s.stopCategories(q.Names, q.Cutoff, s.End)
	if err != nil || selection.Stop == nil || selection.Stop.Before == nil {
		return nil, ErrRecovery
	}
	v := &stopView{names: q.Names, result: selection.Stop, exclude: q.Exclude}
	if q.Start != "" {
		if _, err := time.Parse(time.DateOnly, q.Start); err != nil || (q.Category == "" && allocation == nil) {
			return nil, ErrRecovery
		}
	}
	v.room.Start = q.Start
	if q.Category != "" {
		switch q.Category {
		case "食費", "日用品", "交際費":
			v.room = DraftRoomRequest{Version: s.Version, Category: q.Category, Start: q.Start}
		default:
			return nil, ErrRecovery
		}
	}
	return v, nil
}
