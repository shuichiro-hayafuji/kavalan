package consult

import (
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

// BalanceDates は照会範囲にある基準日の残高だけを返す。日別明細や給与額は含めない。
type BalanceDates struct {
	Ends                                                 []MonthEnd     `json:",omitempty"`
	Before                                               []BeforePayday `json:",omitempty"`
	Through                                              string         `json:",omitempty"`
	EstimatedIncome, Unknown, BudgetGaps, UndatedBudgets int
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
	current, e := s.scenario(base, nil, nil)
	if e != nil {
		return Selection{}, e
	}
	o := Overview{Required: required, Planned: current.Forecast}
	s.addBalanceDates(&o)
	v := &BalanceDates{}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End, BalanceDates: v}
	if q.Kind == "before_paydays" {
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
	// 開始日より前の見込み入金も対象日の残高に影響する。
	v.EstimatedIncome = len(s.estimatedIncome(s.since(), v.Through, ""))
	for _, f := range s.Facts {
		if s.roomUnknown(f) && f.Date <= v.Through {
			v.Unknown++
		}
	}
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
	b.WriteString("日末の予測残高です。")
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
	if v.EstimatedIncome > 0 || v.Unknown > 0 || v.BudgetGaps > 0 {
		fmt.Fprintf(&b, "\n%sまでに見込み入金%d件を含み、未確認の入出金（日付未定を含む）%d件を除外。予算の未設定区間は%d件です。", v.Through, v.EstimatedIncome, v.Unknown, v.BudgetGaps)
	}
	if v.UndatedBudgets > 0 {
		fmt.Fprintf(&b, "\n支払日未定の予算%d件を除外しています。", v.UndatedBudgets)
	}
	return b.String()
}

func BalanceDateTitle(kind string) string {
	switch kind {
	case "month_ends":
		return "暦月末の残高"
	case "period_ends":
		return "家計期間末の残高"
	case "before_paydays":
		return "給料日前日の残高"
	}
	return ""
}
