package consult

// CardPreview は同じ質問で計算済みの一案に限り、今期の一費目を振り替える。
// 予算上限、計算結果、採用操作はモデルから受け取らない。
type CardPreview struct {
	TrialNet                                  *int64 `json:",omitempty"`
	Version, BudgetID, Payment, AvailableFrom string
	Amount, Fee                               int64
	ExcludeEstimatedIncome                    bool
}

func (s Snapshot) previewCardStep(reply Reply, q CardPreview, month string, keepFood bool) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if q.Amount < 0 || q.Amount > 999999999 || q.Fee < 0 || q.Fee > 999999999 || q.BudgetID == "" || len(reply.Proposals[0].Result.Differences) == 0 {
		return Reply{}, ErrChange
	}
	var category string
	for _, b := range s.Budgets {
		if b.ID == q.BudgetID && b.Start <= s.since() && b.End >= s.since() {
			category = b.Category
		}
	}
	if category == "" {
		return Reply{}, ErrChange
	}
	if q.TrialNet != nil && (*q.TrialNet < 1 || *q.TrialNet > 999999999) {
		return Reply{}, ErrChange
	}
	opts := fundingSelection{trial: q.TrialNet, keepFood: keepFood, exclude: q.ExcludeEstimatedIncome, available: q.AvailableFrom, shift: &cardShift{month: month, category: category, payment: q.Payment, amount: q.Amount, fee: q.Fee}}
	reply.Sources = nil
	if q.Payment != "" && s.availableDay(q.Payment) != q.Payment {
		opts.shift.payment = ""
	}

	if (q.TrialNet != nil && q.AvailableFrom == "") || q.AvailableFrom != "" && s.availableDay(q.AvailableFrom) != q.AvailableFrom {
		opts.waitingDate = true
		opts.available = ""
		reply.pendingFunding = &opts
		reply.Text = "副業の最短入金日を見通しの範囲内で年月日で指定してください。"
		return reply, nil
	}
	r, _, err := s.compareProposalFunding(reply, opts, 0, 1)
	return r, err
}
