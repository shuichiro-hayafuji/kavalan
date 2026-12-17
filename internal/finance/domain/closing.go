package domain

import (
	"time"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// 月末残高は給料日基準の期末残高と別に返す。途中で終わる月は含めない。
type MonthEnd struct {
	Date              string
	Required, Planned int64
}

// BeforePayday は入金予定の前日残高と、入金当日に出金が先行する場合の不足額。
type BeforePayday struct {
	MonthEnd
	Payday, Confidence        string
	RequiredRisk, PlannedRisk int64
}

type Closings struct {
	MonthEnds, PeriodEnds []MonthEnd
	BeforePaydays         []BeforePayday
}

// Closings は同一期間の必須支出と予算込みの予測を並べ、入金日前日の残高を求める。
func (w Window) Closings(entries []Entry, linked map[string]string, required, planned []forecast.Day) (Closings, error) {
	if len(required) != len(planned) {
		return Closings{}, ErrChange
	}
	var result Closings
	salaries := map[string]string{}
	for _, entry := range w.SalaryPayments(entries, linked) {
		if salaries[entry.Date] != "estimated" {
			salaries[entry.Date] = entry.Confidence
		}
	}
	for i, day := range required {
		d, err := time.Parse(time.DateOnly, day.Date)
		if err != nil || day.Date != planned[i].Date {
			return Closings{}, ErrChange
		}
		next := d.AddDate(0, 0, 1)
		balance := MonthEnd{day.Date, day.Closing, planned[i].Closing}
		if next.Day() == 1 {
			result.MonthEnds = append(result.MonthEnds, balance)
		}
		if next.Day() == w.Anchor {
			result.PeriodEnds = append(result.PeriodEnds, balance)
		}
		if i+1 < len(required) {
			payday := required[i+1]
			if status, ok := salaries[payday.Date]; ok {
				result.BeforePaydays = append(result.BeforePaydays, BeforePayday{balance, payday.Date, status, payday.DebitFirstGap, planned[i+1].DebitFirstGap})
			}
		}
	}
	return result, nil
}
