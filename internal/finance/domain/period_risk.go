package domain

import "github.com/shuichiro-hayafuji/kavalan/forecast"

// CashRisk は補填前の不足と、過去に必要とした補填を除く追加手取りを区別する。
type CashRisk struct {
	Closing, DebitFirst *GapRange `json:",omitempty"`
	Prior, Additional   int64     `json:",omitempty"`
	FirstAdditional     string    `json:",omitempty"`
}

type GapRange struct {
	FirstDate, WorstDate string
	First, Maximum       int64
	Days                 int
}

func recordGap(g **GapRange, date string, amount int64) {
	if amount <= 0 {
		return
	}
	if *g == nil {
		*g = &GapRange{FirstDate: date, First: amount}
	}
	r := *g
	r.Days++
	if amount > r.Maximum {
		r.Maximum = amount
		r.WorstDate = date
	}
}

func periodRisk(days []forecast.Day) CashRisk {
	var risk CashRisk
	if len(days) > 0 {
		risk.Prior = days[0].Cumulative - days[0].Additional
	}
	for _, d := range days {
		recordGap(&risk.Closing, d.Date, -d.Closing)
		recordGap(&risk.DebitFirst, d.Date, d.DebitFirstGap)
		if d.Additional > 0 {
			if risk.FirstAdditional == "" {
				risk.FirstAdditional = d.Date
			}
			risk.Additional += d.Additional
		}
	}
	return risk
}

type CashPeriod struct {
	RequiredRisk, PlannedRisk CashRisk
	Start                     string
	PeriodAmounts
}

// 照会範囲の前後だけを切り落とし、初日の残高には過去の収支を引き継ぐ。
func (o PeriodLedger) CashPeriods(start, end string) ([]CashPeriod, error) {
	totals, err := o.Balances(start, end, false)
	if err != nil {
		return nil, err
	}
	var out []CashPeriod
	i := 0
	for _, p := range o.Planned.Periods {
		if p.End < start || p.Start > end {
			continue
		}
		from := max(start, p.Start)
		for i < len(o.Planned.Days) && o.Planned.Days[i].Date < from {
			i++
		}
		first := i
		if first >= len(o.Planned.Days) || o.Planned.Days[first].Date != from {
			return nil, ErrChange
		}
		for i < len(o.Planned.Days) && o.Planned.Days[i].Date <= totals[from].End {
			if i >= len(o.Required.Days) || o.Planned.Days[i].Date != o.Required.Days[i].Date {
				return nil, ErrChange
			}
			i++
		}
		out = append(out, CashPeriod{Start: from, PeriodAmounts: totals[from].PeriodAmounts, RequiredRisk: periodRisk(o.Required.Days[first:i]), PlannedRisk: periodRisk(o.Planned.Days[first:i])})
	}
	return out, nil
}
