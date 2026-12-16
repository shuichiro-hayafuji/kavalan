package consult

import (
	"fmt"
	"slices"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/application"
)

const expenseNeed = "未確認の出金を含めると副業はいくら必要"

// 予算の日割りは元の期間で計算し、残高と補填の集計だけを期限で止める。
func (s Snapshot) balanceExpenses(end string) (FundingResult, error) {
	if _, _, err := dates(s.since(), end); err != nil || end > s.End {
		return FundingResult{}, ErrChange
	}
	base, err := s.base()
	if err != nil {
		return FundingResult{}, err
	}
	window := s
	window.End = end
	current, err := window.scenario(base, nil, nil)
	if err != nil {
		return FundingResult{}, err
	}
	f := FundingResult{Version: s.Version, Through: end, IncludeAwaitingExpenses: true}
	f.PendingCount, f.PendingAmount, err = s.pendingThrough(base, true, nil, nil, end)
	if err != nil {
		return FundingResult{}, err
	}
	proposed, err := window.scenario(base, nil, nil)
	if err != nil {
		return FundingResult{}, err
	}
	f.CurrentUndated, f.ProposedUndated = len(current.Undated), len(proposed.Undated)
	f.UnknownFacts, f.Unknown = window.unknownCounts()
	f.Current, f.Proposed, f.FirstIncrease = application.CompareFunding(current.Forecast, proposed.Forecast, "")
	return f, nil
}

func (s Snapshot) compareBalanceExpenses(r *Reply, end string) {
	f, err := s.balanceExpenses(end)
	if err != nil {
		r.Text = "支出を含めた試算ができませんでした。金額と引落予定を確認してください。"
		return
	}
	s.appendBalanceExpense(r, f)
	if len(r.balance.ends) > 1 {
		r.DraftChoices = r.balance.choices()
	}
}

func (s Snapshot) appendBalanceExpense(r *Reply, f FundingResult) {
	end := f.Through
	r.Funding = append(r.Funding, f)
	detail := "予算と見込み入金は両案で維持し、日付と金額が分かる確認待ちの出金だけを加えます。未確認の入金は含めません。"
	r.Sources = append(r.Sources, source("確認待ちの支出を含めた試算", sourcePeriod(s.since(), end), detail))
	if r.Text != "" {
		r.Text += "\n"
	}
	r.Text += fmt.Sprintf("%sまでに必要な追加手取りは、現行の予算で%d円です。", end, f.Current.Total)
	if f.PendingCount == 0 {
		r.Text += "この期限までに試算に加えられる未確認の出金はありません。"
	} else {
		r.Text += fmt.Sprintf("未確認の出金%d件（計%d円）を含めると%d円です。", f.PendingCount, f.PendingAmount, f.Proposed.Total)
		if d := f.FirstIncrease; d != nil {
			r.Text += fmt.Sprintf("最初に差が出るのは%sで、その日までにさらに%d円必要です。", d.Date, d.Extra)
		}
	}
	if n := f.UnknownFacts - f.PendingCount; n > 0 {
		r.Text += fmt.Sprintf("未確認の%d件は引き続き計算から除いています。", n)
	}
	if f.CurrentUndated > 0 || len(s.budgetGapsThrough(end)) > 0 {
		r.Text += "未配分または未設定の予算があるため、必要額は暫定です。"
	}
}

type balanceExpenseRequest struct{ Version, Through string }

// 本人用の内訳と日別残高は送信しない。差額から支出額を推測できる場合がある。
type balanceExpenseSummary struct {
	Through                                    string
	Current, Proposed                          increaseTotals
	FirstIncrease                              *FundingIncrease
	PendingCount, UnknownFacts, UndatedBudgets int
}

func (s Snapshot) balanceExpenseStep(r *Reply, c balanceContext, q balanceExpenseRequest) (balanceExpenseSummary, error) {
	if q.Version != s.Version {
		return balanceExpenseSummary{}, ErrStale
	}
	if !slices.Contains(c.ends, q.Through) {
		return balanceExpenseSummary{}, ErrStep
	}
	for _, prior := range r.Funding {
		if prior.Through == q.Through {
			return balanceExpenseSummary{}, ErrStep
		}
	}
	f, err := s.balanceExpenses(q.Through)
	if err != nil {
		return balanceExpenseSummary{}, err
	}
	s.appendBalanceExpense(r, f)
	return balanceExpenseSummary{
		Through: f.Through, Current: totalsForIncrease(f.Current, ""), Proposed: totalsForIncrease(f.Proposed, ""),
		FirstIncrease: f.FirstIncrease, PendingCount: f.PendingCount, UnknownFacts: f.UnknownFacts, UndatedBudgets: f.CurrentUndated,
	}, nil
}
