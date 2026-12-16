package consult

import "slices"

// FactWindow は試算前の版で残高に計上する入出金の件数。モデルには渡さない。
type FactWindow struct {
	Start, End                                                           string
	ConfirmedIncome, EstimatedIncome, ConfirmedExpense, EstimatedExpense int
	Warning                                                              string `json:",omitempty"`
}

func (s Snapshot) factWindows(r *Reply) []FactWindow {
	var ends []string
	add := func(end string) {
		if end == "" {
			end = s.End
		}
		if !slices.Contains(ends, end) {
			ends = append(ends, end)
		}
	}
	for _, f := range r.Funding {
		add(f.Through)
	}
	for _, room := range r.Rooms {
		add(room.Through)
	}
	if len(ends) == 0 || len(r.Proposals)+len(r.Advice) > 0 {
		add(s.End)
	}
	slices.Sort(ends)
	var out []FactWindow
	for _, end := range ends {
		window := FactWindow{Start: s.since(), End: end}
		for _, f := range s.Facts {
			if f.Date < window.Start || f.Date > end || f.Yen == nil || *f.Yen == 0 || s.Evidence[f.ID].Included || s.linked[f.ID] != "" {
				continue
			}
			switch f.Confidence {
			case "confirmed":
				if *f.Yen > 0 {
					window.ConfirmedIncome++
				} else {
					window.ConfirmedExpense++
				}
			case "estimated":
				if *f.Yen > 0 {
					window.EstimatedIncome++
				} else {
					window.EstimatedExpense++
				}
			}
		}
		noIncome := window.ConfirmedIncome+window.EstimatedIncome == 0
		noExpense := window.ConfirmedExpense+window.EstimatedExpense == 0
		switch {
		case noIncome && noExpense:
			window.Warning = "試算前の入出金はどちらも0件です。使える額と必要な手取りは暫定です。"
		case noExpense:
			window.Warning = "試算前の出金は0件です。使える額が多めに出る可能性があります。"
		case noIncome:
			window.Warning = "試算前の入金は0件です。必要な手取りが多めに出る可能性があります。"
		}
		out = append(out, window)
	}
	return out
}
