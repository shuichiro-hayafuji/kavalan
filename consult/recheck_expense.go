package consult

import "encoding/json"

// 先頭の現行案を除き、提示した順に試算条件だけを残す。
func (x expenseTrial) options(plans []ExpensePlan) []expenseTrial {
	if len(plans) < 2 || plans[0].Amount != 0 {
		return nil
	}
	out := make([]expenseTrial, 0, len(plans)-1)
	for _, plan := range plans[1:] {
		x.amount = plan.Amount
		out = append(out, x)
	}
	return out
}

// 旧版の回答や照会結果を使わず、選択した一時支出を最新の家計に一度だけ加える。
func (b *Book) recheckExpense(c Choice) (refreshedProposal, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	old, err := b.previousChoice(c)
	if err != nil {
		return refreshedProposal{}, err
	}
	if c.Number > len(old.expenses) {
		return refreshedProposal{}, ErrStale
	}
	x := old.expenses[c.Number-1]
	s := b.state
	r := Reply{Version: s.Version, LocalPreview: true, Rechecked: true}
	if !x.valid(s) {
		r.Text = "支払日または期限が最新の見通しの範囲外です。日付を指定して相談し直してください。"
		return refreshedProposal{Reply: r}, nil
	}
	for _, f := range s.Facts {
		if f.Date == x.day && f.Yen != nil && *f.Yen == -x.amount {
			r.Text = "同日同額の出金が登録されているため、支出は追加していません。別の支払いかどうかを確認してください。"
			return refreshedProposal{Reply: r}, nil
		}
	}
	summary, err := s.compareExpense(x)
	if err != nil {
		return refreshedProposal{}, err
	}
	s.describeExpenses(&r, x, []expenseSummary{summary})
	r.Text = "最新の家計で再試算しました。" + r.Text
	r.Sources = []Source{s.expenseSource(x)}
	r.Revision = 1
	id, err := identifier()
	if err != nil {
		return refreshedProposal{}, err
	}
	data, err := json.Marshal(historyItem{Question: "一度だけの支出", Answer: "アプリ内で再試算"})
	if err != nil {
		return refreshedProposal{}, err
	}
	b.threads[id] = &Thread{version: s.Version, revision: r.Revision, expense: x, expenseOptions: x.options(r.ExpensePlans), previous: []string{string(data)}}
	return refreshedProposal{id, r}, nil
}
