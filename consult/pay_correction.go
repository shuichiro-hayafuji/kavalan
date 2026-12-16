package consult

// PayCorrection は本人が選択したときだけ、1回分の訂正画面に渡す。
type PayCorrection struct {
	Key, Use, Payment string
	Before, Amount    int64
}

func (s Snapshot) payCorrections(intent FactIntent) ([]PayCorrection, error) {
	if !intent.NetIncome || intent.Update || intent.Yen == nil || *intent.Yen <= 0 || intent.Date < s.since() || intent.Date > s.End || len(s.Schedule.Rules) == 0 {
		return nil, nil
	}
	plan, err := s.scheduleFor(s.Schedule)
	if err != nil {
		return nil, err
	}
	eligible := map[string]Allocation{}
	for _, line := range plan.Lines {
		if line.Category == intent.Category && line.Payment == intent.Date && line.Yen > 0 && line.Covered == 0 && !line.Review {
			eligible["series/"+line.Key] = line
		}
	}
	var matches []PayCorrection
	for _, f := range s.Facts {
		line, ok := eligible[f.ID]
		if !ok || f.Date != line.Payment || f.Category != line.Category || f.Yen == nil || *f.Yen != line.Yen || f.Confidence != "estimated" || s.linked[f.ID] != "" || s.Evidence[f.ID].Included {
			continue
		}
		if len(matches) >= 40 {
			return nil, ErrCandidate
		}
		matches = append(matches, PayCorrection{Key: line.Key, Use: line.Use, Payment: line.Payment, Before: line.Yen, Amount: *intent.Yen})
	}
	return matches, nil
}
