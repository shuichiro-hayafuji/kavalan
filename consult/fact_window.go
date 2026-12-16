package consult

import (
	"slices"
	"sort"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// FactWindow は試算前の版で残高に計上する入出金の件数。モデルには渡さない。
type FactWindow struct {
	FactPeriod
	Periods []FactPeriod
	Warning string `json:",omitempty"`
}

type FactPeriod struct {
	Start, End                                                           string
	ConfirmedIncome, EstimatedIncome, ConfirmedExpense, EstimatedExpense int
	Missing                                                              string `json:",omitempty"`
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
		// 資金繰りと同じ境界を使い、当期と最終期を試算対象の日付で切る。
		calendar, err := forecast.Project(s.since(), end, s.Anchor, 0, nil, false)
		if err != nil {
			continue
		}
		window := FactWindow{FactPeriod: FactPeriod{Start: s.since(), End: end}}
		for _, p := range calendar.Periods {
			window.Periods = append(window.Periods, FactPeriod{Start: p.Start, End: p.End})
		}
		for _, f := range s.Facts {
			if f.Date < window.Start || f.Date > end || f.Yen == nil || *f.Yen == 0 || s.Evidence[f.ID].Included || s.linked[f.ID] != "" {
				continue
			}
			i := sort.Search(len(window.Periods), func(i int) bool { return window.Periods[i].End >= f.Date })
			period := &window.Periods[i]
			switch f.Confidence {
			case "confirmed":
				if *f.Yen > 0 {
					period.ConfirmedIncome++
				} else {
					period.ConfirmedExpense++
				}
			case "estimated":
				if *f.Yen > 0 {
					period.EstimatedIncome++
				} else {
					period.EstimatedExpense++
				}
			}
		}
		for i := range window.Periods {
			p := &window.Periods[i]
			window.ConfirmedIncome += p.ConfirmedIncome
			window.EstimatedIncome += p.EstimatedIncome
			window.ConfirmedExpense += p.ConfirmedExpense
			window.EstimatedExpense += p.EstimatedExpense
			income := p.ConfirmedIncome + p.EstimatedIncome
			expense := p.ConfirmedExpense + p.EstimatedExpense
			switch {
			case income+expense == 0:
				p.Missing = "入出金ともに0件"
			case income == 0:
				p.Missing = "入金0件"
			case expense == 0:
				p.Missing = "出金0件"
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
