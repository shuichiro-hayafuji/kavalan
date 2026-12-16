package consult

import "strings"

// InputNotice は予測期間内に実際に計上された項目を案内する。登録の網羅性は判定しない。
type InputNotice struct {
	BalanceOnly, CheckFacts, CheckBudgets bool
	Title, Detail                         string
}

func (o Overview) inputNotice(undated bool) *InputNotice {
	income, expense, allocated := false, false, false
	for _, day := range o.Planned.Days {
		line := o.Impact[day.Date]
		income = income || line.Income > 0
		expense = expense || line.Expense < 0
		allocated = allocated || line.Allocation < 0
	}
	missing := len(o.BudgetGaps) > 0
	empty := missing && o.BudgetGaps[0].Category == ""
	n := InputNotice{BalanceOnly: !income && !expense && !allocated, CheckFacts: !income || !expense, CheckBudgets: missing || undated}
	if !n.CheckFacts && !n.CheckBudgets {
		return nil
	}
	n.Title = "見通しに含まれていない項目があります"
	var detail []string
	if n.BalanceOnly {
		n.Title = "基準残高だけの見通しです"
		detail = append(detail, "使える金額を判断する前に、入出金予定と生活費を確認してください。")
	} else if n.CheckFacts {
		label := "入出金"
		if income {
			label = "出金"
		} else if expense {
			label = "入金"
		}
		detail = append(detail, "予測期間の"+label+"予定は計算に含まれていません。")
	}
	if empty {
		detail = append(detail, "予測期間の予算は未設定です。")
	} else if missing {
		detail = append(detail, "予算が未設定の期間があります。")
	}
	if undated {
		detail = append(detail, "支払日が未定の予算は引いていません。")
	}
	n.Detail = strings.Join(detail, "")
	return &n
}
