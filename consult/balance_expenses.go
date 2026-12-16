package consult

import "fmt"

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
	f.Current = summarizeFunding(current.Forecast, "")
	f.Proposed = summarizeFunding(proposed.Forecast, "")
	f.FirstIncrease = firstFundingIncrease(f.Current, f.Proposed)
	return f, nil
}

func (s Snapshot) compareBalanceExpenses(r *Reply, end string) {
	f, err := s.balanceExpenses(end)
	if err != nil {
		r.Text = "支出を含めた試算ができませんでした。金額と引落予定を確認してください。"
		return
	}
	r.Funding = []FundingResult{f}
	detail := "予算と見込み入金は両案で維持し、日付と金額が分かる確認待ちの出金だけを加えます。未確認の入金は含めません。"
	r.Sources = []Source{source("確認待ちの支出を含めた試算", sourcePeriod(s.since(), end), detail)}
	r.Text = fmt.Sprintf("%sまでに必要な追加手取りは、現行の予算で%d円です。", end, f.Current.Total)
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
	if len(r.balance.ends) > 1 {
		r.DraftChoices = r.balance.choices()
	}
}
