package consult

import "encoding/json"

// CardRevision は明示された条件だけを変更する。0円の手数料と見込み入金の再算入も区別する。
type CardRevision struct {
	Delays                 *[]IncomeDelay `json:",omitempty"`
	BudgetID               string         `json:",omitempty"`
	TrialNet               *int64         `json:",omitempty"`
	Version                string
	Amount, Fee            *int64  `json:",omitempty"`
	Payment, AvailableFrom *string `json:",omitempty"`
	ExcludeEstimatedIncome *bool   `json:",omitempty"`
}

type cardHistory struct {
	CardPreview
	Category string
	Month    string `json:",omitempty"`
	KeepFood bool   `json:",omitempty"`
}

func (r Reply) cardHistory() *cardHistory {
	p := r.pendingFunding
	if p == nil || p.shift == nil || len(r.Proposals) != 1 || len(r.Funding) != 1 {
		return nil
	}
	f := r.Funding[0]
	if !f.BudgetPreview || len(f.Moves) != 1+len(p.shift.others) {
		return nil
	}
	m := f.Moves[0]
	return &cardHistory{
		CardPreview: CardPreview{Delays: append([]IncomeDelay(nil), p.delays...), Additional: append([]Deferral(nil), f.Moves[1:]...), TrialNet: p.trial, Version: r.Version, BudgetID: m.BudgetID, Amount: m.Amount, Fee: m.Fee, Payment: m.Payment, AvailableFrom: f.AvailableFrom, ExcludeEstimatedIncome: f.ExcludeEstimatedIncome},
		Category:    p.shift.category, Month: p.shift.month, KeepFood: p.keepFood,
	}
}

func (s Snapshot) previousProposal(diffs []Difference, daily *DailyConversion) (Proposal, error) {
	input := Preview{Version: s.Version}
	for _, d := range diffs {
		limit := d.After
		input.Changes = append(input.Changes, Change{ID: d.ID, Limit: &limit})
	}
	trial, e := s.prepareProposal(diffs)
	if e != nil {
		return Proposal{}, e
	}
	if len(diffs) > 0 && diffs[0].Hold != nil {
		c, e := s.compareWith(trial, input.Changes)
		if e != nil {
			return Proposal{}, e
		}
		c.Differences = diffs
		c.Impact.Payments = trial.changedPayments(diffs)
		return Proposal{Input: input, Result: c}, nil
	}
	c, e := trial.Compare(input.Changes)
	if e != nil {
		return Proposal{}, e
	}
	if len(trial.Budgets) > len(s.Budgets) {
		c.Differences = diffs
		c.Impact.Payments = trial.changedPayments(diffs)
	}
	c.Daily = daily
	return Proposal{Input: input, Result: c}, nil
}

func (s Snapshot) reviseCardStep(reply Reply, previous []string, current *Reply, q CardRevision) (Reply, error) {
	if q.Version != s.Version {
		return Reply{}, ErrStale
	}
	if len(reply.Proposals) != 0 || len(reply.Funding) != 0 || len(previous) == 0 {
		return Reply{}, ErrStep
	}
	var item historyItem
	if json.Unmarshal([]byte(previous[len(previous)-1]), &item) != nil || item.Card == nil || len(item.Alternatives) != 1 || len(item.Alternatives[0]) == 0 {
		return Reply{}, ErrStep
	}
	c := item.Card
	if current != nil {
		c = current.cardHistory()
	}
	if c == nil || c.Version != s.Version {
		return Reply{}, ErrStale
	}
	p, err := s.previousProposal(item.Alternatives[0], item.Daily)
	if err != nil {
		return Reply{}, err
	}
	reply.Proposals = []Proposal{p}
	if q.TrialNet != nil {
		c.TrialNet = q.TrialNet
		if *q.TrialNet == 0 {
			c.TrialNet = nil
		}
	}
	if q.BudgetID == "" && len(c.Additional) > 0 && (q.Amount != nil || q.Fee != nil || q.Payment != nil) {
		return Reply{}, ErrChange
	}
	if q.BudgetID != "" && q.BudgetID != c.BudgetID {
		var target *Deferral
		for i := range c.Additional {
			if c.Additional[i].BudgetID == q.BudgetID {
				target = &c.Additional[i]
			}
		}
		if target == nil {
			return Reply{}, ErrStep
		}
		if q.Amount != nil {
			target.Amount = *q.Amount
		}
		if q.Fee != nil {
			target.Fee = *q.Fee
		}
		if q.Payment != nil {
			target.Payment = *q.Payment
		}
	} else {
		if q.Amount != nil {
			c.Amount = *q.Amount
		}
		if q.Fee != nil {
			c.Fee = *q.Fee
		}
		if q.Payment != nil {
			c.Payment = *q.Payment
			if c.Payment != "" && s.availableDay(c.Payment) == c.Payment {
				c.Month = ""
			}
		}
	}
	if q.AvailableFrom != nil {
		c.AvailableFrom = *q.AvailableFrom
	}
	if q.ExcludeEstimatedIncome != nil {
		c.ExcludeEstimatedIncome = *q.ExcludeEstimatedIncome
		if c.ExcludeEstimatedIncome {
			c.Delays = nil
		}
	}
	if q.Delays != nil {
		c.Delays = *q.Delays
		if len(c.Delays) > 0 && q.ExcludeEstimatedIncome == nil {
			c.ExcludeEstimatedIncome = false
		}
	}
	return s.previewCardStep(reply, c.CardPreview, c.Month, c.KeepFood)
}
