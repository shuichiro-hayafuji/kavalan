package consult

import "fmt"

const (
	keepExpense     = "追加せずに残高を確認"
	separateExpense = "別の支出として再試算"
)

// 支払日と金額だけでは同じ取引かを断定しない。未確認の予定も照合する。
func (s Snapshot) expenseOverlap(x expenseTrial) bool {
	for _, f := range s.Facts {
		if f.Date == x.day && f.Yen != nil && *f.Yen == -x.amount {
			return true
		}
	}
	return false
}

func (r *Reply) holdExpense(x expenseTrial) {
	x.held = true
	r.expense = x
	r.ExpenseHeld = true
	r.Text = fmt.Sprintf("%sに同日同額の出金（%d円）があります。%sまでの残高に、この支出をもう1件加えますか？", x.day, x.amount, x.end)
	r.Sources = append(r.Sources, source("支出の重複確認", x.day, "未確認の予定を含め、支払日と金額を照合しました。支出はまだ追加していません。"))
	r.DraftChoices = []string{keepExpense, separateExpense}
}

// 選択は今回の試算にだけ適用する。登録時の別取引確認には引き継がない。
func (s Snapshot) resolveExpense(q string, x expenseTrial) (Reply, expenseTrial, bool, error) {
	r := Reply{Version: s.Version, LocalPreview: true}
	if !x.held || !x.valid(s) || !s.expenseOverlap(x) {
		r.Text = "確認待ちの支出がありません。金額と支払日を指定してください。"
		return r, expenseTrial{}, true, nil
	}
	x.held = false
	if q == separateExpense {
		summary, err := s.compareExpense(x)
		if err != nil {
			return Reply{}, expenseTrial{}, true, err
		}
		s.describeExpenses(&r, x, []expenseSummary{summary})
		r.Text = "別の支出として試算しました。" + r.Text
		r.Sources = []Source{s.expenseSource(x)}
		return r, x, true, nil
	}
	events, err := s.base()
	if err != nil {
		return Reply{}, expenseTrial{}, true, err
	}
	s.End = x.end
	current, err := s.scenario(events, nil, nil)
	if err != nil {
		return Reply{}, expenseTrial{}, true, err
	}
	days := current.Forecast.Days
	plan := summarizeFunding(current.Forecast, "")
	r.Text = fmt.Sprintf("支出を追加せずに計算しました。%sの日末残高は%d円（補填前）、期限までに必要な追加手取りは%d円です。", x.end, days[len(days)-1].Closing, plan.Total)
	if n, _ := s.unknownCounts(); n > 0 {
		r.Text += fmt.Sprintf("未確認の入出金%d件を除いた暫定値です。", n)
	}
	if len(current.Undated) > 0 || len(s.budgetGapsThrough(x.end)) > 0 {
		r.Text += "未配分または未設定の予算があるため、必要額は暫定です。"
	}
	r.Sources = []Source{source("現行の家計", sourcePeriod(s.since(), x.end), "登録済みの見込みと予算を含め、重複の可能性がある支出は追加していません。")}
	r.ExpensePlans = []ExpensePlan{{Plan: plan}}
	return r, x, true, nil
}
