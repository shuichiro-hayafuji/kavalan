// Package domain は家計の業務ルールを扱う。
package domain

import "github.com/shuichiro-hayafuji/kavalan/forecast"

type Deadline struct {
	Date                   string
	Additional, Cumulative int64
}
type FundingPeriod struct {
	forecast.Period
	Closing, Cumulative int64
}
type FundingPlan struct {
	Periods                []FundingPeriod
	Deadlines              []Deadline
	DebitRisks             []Deadline
	Total, BeforeAvailable int64
}

// FundingIncrease は同じ予測期間で、変更後の累計が初めて上回る日を示す。
type FundingIncrease struct {
	Date                     string
	Current, Proposed, Extra int64
}

func FirstFundingIncrease(current, proposed FundingPlan) *FundingIncrease {
	var previous int64
	i := 0
	for _, due := range proposed.Deadlines {
		for i < len(current.Deadlines) && current.Deadlines[i].Date <= due.Date {
			previous = current.Deadlines[i].Cumulative
			i++
		}
		if due.Cumulative > previous {
			return &FundingIncrease{Date: due.Date, Current: previous, Proposed: due.Cumulative, Extra: due.Cumulative - previous}
		}
	}
	return nil
}

// Summarize は入金可能日より前に必要な額と各期限の追加額を分ける。
func Summarize(r forecast.Report, available string) FundingPlan {
	plan := FundingPlan{}
	i := 0
	for _, p := range r.Periods {
		period := FundingPeriod{Period: p}
		for i < len(r.Days) && r.Days[i].Date <= p.End {
			d := r.Days[i]
			i++
			if d.DebitFirstGap > 0 {
				plan.DebitRisks = append(plan.DebitRisks, Deadline{Date: d.Date, Additional: d.DebitFirstGap})
			}
			if d.Additional > 0 {
				plan.Total += d.Additional
				plan.Deadlines = append(plan.Deadlines, Deadline{d.Date, d.Additional, plan.Total})
				if d.Date < available {
					plan.BeforeAvailable = plan.Total
				}
			}
			period.Closing = d.Closing
		}
		period.Cumulative = plan.Total
		plan.Periods = append(plan.Periods, period)
	}
	return plan
}
