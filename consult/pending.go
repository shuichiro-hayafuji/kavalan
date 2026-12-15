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
		if !s.roomUnknown(f) || managedID(f.ID) || strings.HasPrefix(f.ID, "csv/") {
			continue
		}
		evidence := s.Evidence[f.ID]
		if evidence.Source == "" {
			evidence.Source = "本人の入力"
		}
		p.Rows = append(p.Rows, RowReview{Before: &f, Status: "updated", Candidate: Candidate{Fact: f, Evidence: evidence}})
	}
	return p
}
