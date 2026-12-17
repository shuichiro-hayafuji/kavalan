package domain

import "github.com/shuichiro-hayafuji/kavalan/forecast"

// DayWarning は各表示で注意が必要な日と、残高に含めなかった予定の費目を示す。
type DayWarning struct {
	Required, Planned bool
	Missing           []string `json:",omitempty"`
	Awaiting          []string `json:",omitempty"`
}

func (w Window) Warnings(entries []Entry, required, planned forecast.Report) map[string]DayWarning {
	dates := map[string]DayWarning{}
	for _, e := range entries {
		if e.Date == "" || !w.Unknown(e) {
			continue
		}
		a := dates[e.Date]
		switch PendingKind(e.Fact) {
		case "amount":
			a.Missing = append(a.Missing, e.Category)
		case "awaiting":
			a.Awaiting = append(a.Awaiting, e.Category)
		default:
			continue
		}
		a.Required, a.Planned = true, true
		dates[e.Date] = a
	}
	for _, report := range []struct {
		days    []forecast.Day
		planned bool
	}{{required.Days, false}, {planned.Days, true}} {
		for _, d := range report.days {
			if d.Closing >= 0 && d.DebitFirstGap <= 0 {
				continue
			}
			a := dates[d.Date]
			if report.planned {
				a.Planned = true
			} else {
				a.Required = true
			}
			dates[d.Date] = a
		}
	}
	return dates
}
