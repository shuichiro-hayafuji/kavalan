package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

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

type PendingSummary = domain.PendingSummary

func (s Snapshot) pendingSummary() *PendingSummary {
	return s.projectionWindow().PendingSummary(s.projectionEntries())
}
func (s Snapshot) editablePending(f Fact) bool {
	return s.projectionWindow().EditablePending(s.projectionEntry(f))
}

// 本人用の内訳と更新候補を同じ版で照合する。更新権限の判定には使わない。
func (s Snapshot) pendingKey(f Fact) string {
	if !s.editablePending(f) {
		return ""
	}
	return sum([]byte("pending\x00" + s.Version + "\x00" + f.ID))
}

func pendingKind(f Fact) string { return domain.PendingKind(domain.Fact(f)) }
