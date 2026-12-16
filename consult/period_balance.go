package consult

import (
	"math/big"
	"sort"
	"strconv"
)

// PeriodBalance は補填前の残高と増減。期間内の総入金や総出金は日末残高の
// 計算範囲を超えることがあるので、円単位の整数を十進文字列で渡す。
type PeriodBalance struct {
	End                                                            string
	RequiredOpening, PlannedOpening                                string
	Income, EstimatedIncome, Expense, EstimatedExpense, Allocation string
	RequiredClosing, PlannedClosing                                string
}

func (o Overview) periodBalances() map[string]PeriodBalance {
	periods := o.PlannedFunding.Periods
	type amounts struct{ income, estimatedIncome, expense, estimatedExpense, allocation big.Int }
	totals := make([]amounts, len(periods))
	for _, e := range o.Entries {
		if e.Reason != "" || e.Yen == nil || *e.Yen == 0 {
			continue
		}
		i := sort.Search(len(periods), func(i int) bool { return periods[i].End >= e.Date })
		if i == len(periods) || e.Date < periods[i].Start {
			continue
		}
		a := &totals[i]
		n := big.NewInt(*e.Yen)
		switch {
		case e.Budget:
			a.allocation.Add(&a.allocation, n)
		case n.Sign() > 0:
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
	}
	out := make(map[string]PeriodBalance, len(periods))
	for i, p := range periods {
		a := &totals[i]
		d := o.Impact[p.Start]
		out[p.Start] = PeriodBalance{
			End: p.End, RequiredOpening: strconv.FormatInt(d.RequiredOpening, 10), PlannedOpening: strconv.FormatInt(d.PlannedOpening, 10),
			Income: a.income.String(), EstimatedIncome: a.estimatedIncome.String(), Expense: a.expense.String(), EstimatedExpense: a.estimatedExpense.String(), Allocation: a.allocation.String(),
			RequiredClosing: strconv.FormatInt(o.RequiredFunding.Periods[i].Closing, 10), PlannedClosing: strconv.FormatInt(p.Closing, 10),
		}
	}
	return out
}
