package domain

import (
	"fmt"
	"math/big"
	"sort"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// PeriodBalance は補填前の残高と増減。期間内の総入金や総出金は日末残高の
// 計算範囲を超えることがあるので、円単位の整数を十進文字列で渡す。
type PeriodBalance struct {
	Sources []PeriodSource
	PeriodAmounts
}

// PeriodAmounts は相談に渡す集計値。本人向けの明細や費目は含めない。
type PeriodAmounts struct {
	End                                                            string
	RequiredOpening, PlannedOpening                                string
	Income, EstimatedIncome, Expense, EstimatedExpense, Allocation string
	RequiredClosing, PlannedClosing                                string
}

type PeriodEntry struct {
	Date, Category, Confidence, Mode string
	Budget                           bool
	Yen                              int64
}

// PeriodLedger は同一期間の検証済みの日別予測と集計対象の行を受け取る。
type PeriodLedger struct {
	Required, Planned forecast.Report
	Impact            DailyImpacts
	Entries           []PeriodEntry
}

func (o PeriodLedger) Balances(start, end string, details bool) (map[string]PeriodBalance, error) {
	type span struct {
		Start, End string
		last       int
	}
	var periods []span
	last := 0
	for _, p := range o.Planned.Periods {
		if p.End < start || p.Start > end {
			continue
		}
		until := min(end, p.End)
		for last < len(o.Planned.Days) && o.Planned.Days[last].Date < until {
			last++
		}
		if last >= len(o.Planned.Days) || last >= len(o.Required.Days) || o.Planned.Days[last].Date != until || o.Required.Days[last].Date != until {
			return nil, ErrChange
		}
		periods = append(periods, span{max(start, p.Start), until, last})
	}
	type amounts struct {
		sources                                                        map[sourceKey]*sourceTotal
		income, estimatedIncome, expense, estimatedExpense, allocation big.Int
	}
	totals := make([]amounts, len(periods))
	for _, e := range o.Entries {
		if e.Yen == 0 {
			continue
		}
		i := sort.Search(len(periods), func(i int) bool { return periods[i].End >= e.Date })
		if i == len(periods) || e.Date < periods[i].Start {
			continue
		}
		a := &totals[i]
		n := big.NewInt(e.Yen)
		kind := "expense"
		switch {
		case e.Budget:
			kind = "budget"
			a.allocation.Add(&a.allocation, n)
		case n.Sign() > 0:
			kind = "income"
			a.income.Add(&a.income, n)
			if e.Confidence == "estimated" {
				a.estimatedIncome.Add(&a.estimatedIncome, n)
			}
		default:
			a.expense.Add(&a.expense, n)
			if e.Confidence == "estimated" {
				a.estimatedExpense.Add(&a.estimatedExpense, n)
			}
		}
		if !details {
			continue
		}
		if a.sources == nil {
			a.sources = make(map[sourceKey]*sourceTotal)
		}
		key := sourceKey{kind, e.Category}
		group := a.sources[key]
		if group == nil {
			group = &sourceTotal{}
			a.sources[key] = group
		}
		group.sum.Add(&group.sum, n)
		group.lines = append(group.lines, SourceLine{Date: e.Date, Yen: n.String(), Confidence: e.Confidence, Mode: e.Mode})
	}
	out := make(map[string]PeriodBalance, len(periods))
	for i, p := range periods {
		a := &totals[i]
		d, ok := o.Impact[p.Start]
		if !ok {
			return nil, ErrChange
		}
		out[p.Start] = PeriodBalance{
			Sources: groupSources(a.sources),
			PeriodAmounts: PeriodAmounts{End: p.End, RequiredOpening: fmt.Sprint(d.RequiredOpening), PlannedOpening: fmt.Sprint(d.PlannedOpening),
				Income: a.income.String(), EstimatedIncome: a.estimatedIncome.String(), Expense: a.expense.String(), EstimatedExpense: a.estimatedExpense.String(), Allocation: a.allocation.String(),
				RequiredClosing: fmt.Sprint(o.Required.Days[p.last].Closing), PlannedClosing: fmt.Sprint(o.Planned.Days[p.last].Closing)},
		}
	}
	return out, nil
}

type sourceTotal struct {
	sum   big.Int
	lines []SourceLine
}
type sourceKey struct{ kind, category string }
type SourceLine struct{ Date, Yen, Confidence, Mode string }
type PeriodSource struct {
	Kind, Category, Total string
	Lines                 []SourceLine
}

// 同じ費目でも入金・出金・残り予算は相殺せず、別々にたどれるようにする。
func groupSources(rows map[sourceKey]*sourceTotal) []PeriodSource {
	out := make([]PeriodSource, 0, len(rows))
	for k, group := range rows {
		lines := group.lines
		sort.SliceStable(lines, func(i, j int) bool { return lines[i].Date < lines[j].Date })
		out = append(out, PeriodSource{k.kind, k.category, group.sum.String(), lines})
	}
	rank := map[string]int{"income": 0, "expense": 1, "budget": 2}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Kind != b.Kind {
			return rank[a.Kind] < rank[b.Kind]
		}
		if a.Lines[0].Date != b.Lines[0].Date {
			return a.Lines[0].Date < b.Lines[0].Date
		}
		return a.Category < b.Category
	})
	return out
}
