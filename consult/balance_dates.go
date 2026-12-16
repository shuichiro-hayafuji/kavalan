package consult

import (
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// BalanceDates は基準日の残高や期間合計を返す。明細や費目名は含めない。
type BalanceDates struct {
	Cash                                                                   []CashPeriod   `json:",omitempty"`
	Ends                                                                   []MonthEnd     `json:",omitempty"`
	Before                                                                 []BeforePayday `json:",omitempty"`
	Through                                                                string         `json:",omitempty"`
	EstimatedIncome, EstimatedExpense, Unknown, BudgetGaps, UndatedBudgets int
	UnknownBreakdown                                                       RoomUnknown
}

func (s Snapshot) balanceDates(q Query) (Selection, error) {
	if q.Category != "" || q.Start < s.since() {
		return Selection{}, ErrCandidate
	}
	base, e := s.base()
	if e != nil {
		return Selection{}, e
	}
	required, e := forecast.Project(s.since(), s.End, s.Anchor, s.Opening, base, false)
	if e != nil {
		return Selection{}, e
	}
	var record func(Budget, string, int64)
	var entries []CashEntry
	if q.Kind == "period_cash" {
		s.explain(required)
		for _, f := range s.Facts {
			if f.Date >= q.Start && f.Date <= q.End && required.Excluded["fact/"+f.ID] == "" {
				entries = append(entries, CashEntry{Date: f.Date, Yen: f.Yen, Confidence: f.Confidence})
			}
		}
		record = func(_ Budget, date string, n int64) {
			if date >= q.Start && date <= q.End {
				entries = append(entries, CashEntry{Date: date, Yen: &n, Budget: true})
			}
		}
	}
	current, e := s.scenario(base, nil, record)
	if e != nil {
		return Selection{}, e
	}
	o := Overview{Required: required, Planned: current.Forecast}
	if q.Kind != "period_cash" {
		s.addBalanceDates(&o)
	}
	v := &BalanceDates{}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End, BalanceDates: v}
	if q.Kind == "period_cash" {
		o.Entries = entries
		o.buildImpact(s.Opening)
		v.Cash = o.cashPeriods(q.Start, q.End)
		v.Through = q.End
	} else if q.Kind == "before_paydays" {
		for _, row := range o.BeforePaydays {
			if row.Date >= q.Start && row.Payday <= q.End {
				v.Before = append(v.Before, row)
				v.Through = row.Payday
			}
		}
	} else {
		ends := o.MonthEnds
		if q.Kind == "period_ends" {
			ends = o.PeriodEnds
		}
		for _, row := range ends {
			if row.Date >= q.Start && row.Date <= q.End {
				v.Ends = append(v.Ends, row)
				v.Through = row.Date
			}
		}
	}
	if v.Through == "" {
		return r, nil
	}
	// 照会開始日より前の見込みも期首残高に含まれる。
	for _, f := range s.Facts {
		if f.Confidence != "estimated" || f.Date > v.Through || f.Date < s.since() || s.Evidence[f.ID].Included || s.linked[f.ID] != "" {
			continue
		}
		if *f.Yen > 0 {
			v.EstimatedIncome++
		} else if *f.Yen < 0 {
			v.EstimatedExpense++
		}
	}
	v.Unknown, v.UnknownBreakdown = s.unknownCountsThrough(v.Through)
	v.BudgetGaps = len(s.budgetGapsThrough(v.Through))
	for _, b := range s.Budgets {
		if b.Start <= v.Through && current.Undated[b.ID] > 0 {
			v.UndatedBudgets++
		}
	}
	return r, nil
}

func (v BalanceDates) Description(kind string) string {
	if v.Through == "" {
		if kind == "before_paydays" {
			return "照会範囲に前日と給料日の両方がそろう給与予定はありません。"
		}
		return "照会範囲に該当する期末日はありません。"
	}
	var b strings.Builder
	if kind == "period_cash" {
		b.WriteString("反映済みの入出金と予算に基づく補填前の予測です。出金と予算はマイナス表示です。見込みは各合計に含みます。")
		for _, p := range v.Cash {
			fmt.Fprintf(&b, "\n%s\n入金 %s円（うち見込み %s円）、出金 %s円（うち見込み %s円）、予算 %s円\n必須支出のみ %s円 → %s円、予算込み %s円 → %s円", sourcePeriod(p.Start, p.End), p.Income, p.EstimatedIncome, p.Expense, p.EstimatedExpense, p.Allocation, p.RequiredOpening, p.RequiredClosing, p.PlannedOpening, p.PlannedClosing)
			b.WriteString("\n" + p.riskDescription())
		}
		b.WriteString("\n各期の不足額と出金順による不足額は足し合わせません。期末残高は使える金額とは異なります。")
	} else {
		b.WriteString("日末の予測残高です。")
	}
	balance := func(row MonthEnd) {
		fmt.Fprintf(&b, "\n%s　必須支出のみ %d円、予算込み %d円", row.Date, row.Required, row.Planned)
	}
	for _, row := range v.Ends {
		balance(row)
	}
	for _, row := range v.Before {
		balance(row.MonthEnd)
		status := "確定"
		if row.Confidence == "estimated" {
			status = "見込み"
		}
		fmt.Fprintf(&b, "\n給料日 %s（%s）", row.Payday, status)
		if row.RequiredRisk > 0 || row.PlannedRisk > 0 {
			fmt.Fprintf(&b, "。出金が先なら不足額は必須支出のみ %d円、予算込み %d円", row.RequiredRisk, row.PlannedRisk)
		}
	}
	v.writeWarnings(&b)
	return b.String()
}

func (v BalanceDates) writeWarnings(b *strings.Builder) {
	if v.EstimatedIncome > 0 || v.EstimatedExpense > 0 {
		fmt.Fprintf(b, "\n%sまでの残高に見込み入金%d件、見込み出金%d件を含みます。", v.Through, v.EstimatedIncome, v.EstimatedExpense)
	}
	if v.Unknown > 0 {
		u := v.UnknownBreakdown
		var parts []string
		for _, part := range []struct {
			label string
			count int
		}{{"入金", u.Income}, {"出金", u.Debit}, {"金額不明", u.MissingAmount}, {"金額が0円の記録", u.Zero}} {
			if part.count > 0 {
				parts = append(parts, fmt.Sprintf("%s%d件", part.label, part.count))
			}
		}
		fmt.Fprintf(b, "\n未確認の入出金%d件を除外した暫定の残高です（%s）。", v.Unknown, strings.Join(parts, "、"))
		if u.Undated > 0 {
			fmt.Fprintf(b, "うち日付未定%d件。", u.Undated)
		}
		if u.Debit > 0 || u.MissingAmount > 0 {
			b.WriteString("支払いが確定すると残高が下がる可能性があります。")
		}
	}
	if v.BudgetGaps > 0 {
		fmt.Fprintf(b, "\n%sまでに予算の未設定区間が%d件あります。", v.Through, v.BudgetGaps)
	}
	if v.UndatedBudgets > 0 {
		fmt.Fprintf(b, "\n支払日未定の予算%d件を除外しています。", v.UndatedBudgets)
	}

}

func BalanceDateTitle(kind string) string {
	switch kind {
	case "period_cash":
		return "期間別の資金繰り"
	case "month_ends":
		return "暦月末の残高"
	case "period_ends":
		return "家計期間末の残高"
	case "before_paydays":
		return "給料日前日の残高"
	}
	return ""
}

type CashPeriod struct {
	RequiredRisk, PlannedRisk CashRisk
	Start                     string
	PeriodAmounts
}

// 照会範囲の前後だけを切り落とし、初日の残高には過去の収支を引き継ぐ。
func (o Overview) cashPeriods(start, end string) []CashPeriod {
	totals := o.periodBalances(start, end, false)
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
		for i < len(o.Planned.Days) && o.Planned.Days[i].Date <= totals[from].End {
			i++
		}
		out = append(out, CashPeriod{Start: from, PeriodAmounts: totals[from].PeriodAmounts, RequiredRisk: periodRisk(o.Required.Days[first:i]), PlannedRisk: periodRisk(o.Planned.Days[first:i])})
	}
	return out
}
