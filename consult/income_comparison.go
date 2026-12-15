package consult

import "github.com/shuichiro-hayafuji/kavalan/forecast"

// 呼び出しごとに作った試算用のイベントだけを変更する。
func omitEstimatedIncome(base []forecast.Event, estimates []Fact) int {
	skip := map[string]bool{}
	for _, f := range estimates {
		skip["fact/"+f.ID] = true
	}
	n := 0
	for i, event := range base {
		if skip[event.ID] {
			base[i].Yen = nil
			n++
		}
	}
	return n
}

type IncomeComparison struct {
	Count             int
	Required, Planned IncomeImpact
}

type IncomeImpact struct {
	CurrentFirst, First string
	// FirstExtra は、同じ日までに必要な手取りの累計が初めて基準を上回る時点。
	FirstExtra          *IncomeDifference
	FirstDebit          *IncomeDifference
	CurrentTotal, Total int64
	Periods             []FundingPeriod
	Deadlines           []Deadline
}

type IncomeDifference struct {
	Date             string
	Current, Without int64
}

func incomeImpact(current, without forecast.Report, plan FundingPlan) IncomeImpact {
	alt := summarizeFunding(without, "")
	out := IncomeImpact{CurrentTotal: plan.Total, Total: alt.Total, Periods: alt.Periods, Deadlines: alt.Deadlines}
	if len(plan.Deadlines) > 0 {
		out.CurrentFirst = plan.Deadlines[0].Date
	}
	if len(alt.Deadlines) > 0 {
		out.First = alt.Deadlines[0].Date
	}
	var before, after int64
	for i, day := range without.Days {
		original := current.Days[i]
		before += original.Additional
		after += day.Additional
		if out.FirstExtra == nil && after > before {
			out.FirstExtra = &IncomeDifference{day.Date, before, after}
		}
		if out.FirstDebit == nil && day.DebitFirstGap > original.DebitFirstGap {
			out.FirstDebit = &IncomeDifference{day.Date, original.DebitFirstGap, day.DebitFirstGap}
		}
	}
	return out
}

func (s Snapshot) withoutIncome(base []forecast.Event, o Overview) (*IncomeComparison, error) {
	count := omitEstimatedIncome(base, o.EstimatedIncome)
	return s.compareFundingEvents(base, o, count)
}

func (s Snapshot) compareFundingEvents(base []forecast.Event, o Overview, count int) (*IncomeComparison, error) {
	required, err := forecast.Project(s.since(), s.End, s.Anchor, s.Opening, base, false)
	if err != nil {
		return nil, err
	}
	planned, err := s.scenario(base, nil, nil)
	if err != nil {
		return nil, err
	}
	return &IncomeComparison{Count: count, Required: incomeImpact(o.Required, required, o.RequiredFunding), Planned: incomeImpact(o.Planned, planned.Forecast, o.PlannedFunding)}, nil
}
