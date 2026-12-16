package domain

import (
	"sort"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

type Coverage struct {
	Total         int64
	FirstDeadline string
}

func PlanCoverage(plan FundingPlan) Coverage {
	c := Coverage{Total: plan.Total}
	if len(plan.Deadlines) > 0 {
		c.FirstDeadline = plan.Deadlines[0].Date
	}
	return c
}

// ReliefWindow はカード払いで累計の必要手取りが少なくなる連続期間。
// Ends は差がなくなる最初の日。期間内に差がなくならないときは空欄。
type ReliefWindow struct {
	Start, Ends   string
	Initial, Peak int64
	PeakDate      string
}

func ReliefWindows(before, after FundingPlan) []ReliefWindow {
	// 同じ日の変化をまとめ、期限が片方にしかない日にも累計の差を引き継ぐ。
	change := make(map[string]int64)
	for _, d := range before.Deadlines {
		change[d.Date] += d.Additional
	}
	for _, d := range after.Deadlines {
		change[d.Date] -= d.Additional
	}
	var dates []string
	for date := range change {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	var windows []ReliefWindow
	var gap int64
	for _, date := range dates {
		next := gap + change[date]
		switch {
		case gap <= 0 && next > 0:
			windows = append(windows, ReliefWindow{Start: date, Initial: next, Peak: next, PeakDate: date})
		case gap > 0 && next <= 0:
			windows[len(windows)-1].Ends = date
		case gap > 0 && next > windows[len(windows)-1].Peak:
			w := &windows[len(windows)-1]
			w.Peak, w.PeakDate = next, date
		}
		gap = next
	}
	return windows
}

type PostponeComparison struct {
	Current, Proposed Coverage
	Relief            []ReliefWindow   `json:",omitempty"`
	FirstIncrease     *FundingIncrease `json:",omitempty"`
	WithoutFee        *Coverage        `json:",omitempty"`
	DebitFirstGap     int64
}

func ComparePostponement(before, after forecast.Report, date string, fee int64, matched bool) PostponeComparison {
	a, z := Summarize(before, ""), Summarize(after, "")
	out := PostponeComparison{Current: PlanCoverage(a), Proposed: PlanCoverage(z)}
	// 銀行明細と同時に照合した場合、二重計上の解消分を延期の効果に含めない。
	if !matched {
		out.Relief = ReliefWindows(a, z)
		out.FirstIncrease = FirstFundingIncrease(a, z)
		if fee > 0 {
			out.WithoutFee = &Coverage{}
		}
	}
	for _, d := range after.Days {
		if d.Date == date {
			out.DebitFirstGap = d.DebitFirstGap
		}
		if out.WithoutFee == nil || d.Closing >= 0 {
			continue
		}
		// 未補填の日末残高から、追加手数料だけを除いた場合の最大不足額を取る。
		gap := -d.Closing
		if d.Date >= date {
			gap -= fee
		}
		if gap > out.WithoutFee.Total {
			out.WithoutFee.Total = gap
			if out.WithoutFee.FirstDeadline == "" {
				out.WithoutFee.FirstDeadline = d.Date
			}
		}
	}
	return out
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

func CompareIncome(current, without forecast.Report, plan FundingPlan) (IncomeImpact, error) {
	if len(current.Days) != len(without.Days) {
		return IncomeImpact{}, ErrChange
	}
	alt := Summarize(without, "")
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
		if original.Date != day.Date {
			return IncomeImpact{}, ErrChange
		}
		before += original.Additional
		after += day.Additional
		if out.FirstExtra == nil && after > before {
			out.FirstExtra = &IncomeDifference{day.Date, before, after}
		}
		if out.FirstDebit == nil && day.DebitFirstGap > original.DebitFirstGap {
			out.FirstDebit = &IncomeDifference{day.Date, original.DebitFirstGap, day.DebitFirstGap}
		}
	}
	return out, nil
}
