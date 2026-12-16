package consult

// CardPreview は同じ質問で計算済みの一案に限り、今期の指定費目を振り替える。
// 予算上限、計算結果、採用操作はモデルから受け取らない。
type CardPreview struct {
	Delays                                    []IncomeDelay `json:",omitempty"`
	Additional                                []Deferral    `json:",omitempty"`
	TrialNet                                  *int64        `json:",omitempty"`
	Version, BudgetID, Payment, AvailableFrom string
	Amount, Fee                               int64
	ExcludeEstimatedIncome                    bool
}

func (s Snapshot) previewCardStep(reply Reply, q CardPreview, month string, keepFood bool) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if len(reply.Proposals) != 1 || len(reply.Proposals[0].Result.Differences) == 0 {
		return Reply{}, ErrChange
	}
	if q.TrialNet != nil && (*q.TrialNet < 1 || *q.TrialNet > 999999999) {
		return Reply{}, ErrChange
	}
	if len(q.Additional)+len(q.Delays) >= 100 {
		return Reply{}, ErrLimit
	}
	active := make(map[string]string)
	for _, b := range s.Budgets {
		if b.Start <= s.since() && b.End >= s.since() {
			active[b.ID] = b.Category
		}
	}
	opts := fundingSelection{delays: q.Delays, trial: q.TrialNet, keepFood: keepFood, exclude: q.ExcludeEstimatedIncome, available: q.AvailableFrom}
	first := Deferral{BudgetID: q.BudgetID, Payment: q.Payment, Amount: q.Amount, Fee: q.Fee}
	for _, m := range append([]Deferral{first}, q.Additional...) {
		category := active[m.BudgetID]
		if category == "" || m.BudgetID == "" || m.Amount < 0 || m.Amount > 999999999 || m.Fee < 0 || m.Fee > 999999999 {
			return Reply{}, ErrChange
		}
		delete(active, m.BudgetID)
		c := cardShift{category: category, payment: m.Payment, amount: m.Amount, fee: m.Fee}
		if s.availableDay(m.Payment) != m.Payment {
			c.payment = ""
		}
		if opts.shift == nil {
			c.month = month
			opts.shift = &c
		} else {
			opts.shift.others = append(opts.shift.others, c)
		}
	}
	reply.Sources = nil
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
