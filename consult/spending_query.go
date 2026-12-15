package consult

import (
	"math"
	"strings"
)

// SpendingSummary は登録した購入の集計だけを返す。品名、カード名、明細IDは照会結果に含めない。
type SpendingSummary struct {
	Mix                                                *PaymentMix `json:",omitempty"`
	Start, End, Category                               string
	Purchases, Used, Later, Due, Earlier, EstimatedDue int64
	Count, DueCount                                    int
}

func (s Snapshot) spending(q Query) (Selection, error) {
	period := q.Kind == "spending_period" || q.Kind == "payment_mix_period"
	mix := q.Kind == "payment_mix" || q.Kind == "payment_mix_period"
	if q.Category != "" && strings.TrimSpace(q.Category) == "" || period && q.Start != q.End {
		return Selection{}, ErrCandidate
	}
	ledger, err := s.Ledger()
	if err != nil {
		return Selection{}, err
	}
	var payments map[string]Fact
	if mix {
		payments = map[string]Fact{}
		for _, f := range s.Facts {
			payments[f.ID] = f
		}
	}
	categories := make(map[string]string)
	for _, b := range ledger.Budgets {
		categories[b.ID] = b.Category
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	for _, p := range ledger.Periods {
		if p.Start > q.End || p.End < q.Start {
			continue
		}
		a, b := max(q.Start, p.Start), min(q.End, p.End)
		if period {
			a, b = p.Start, p.End
			r.Start, r.End = a, b
		}
		row := SpendingSummary{Start: a, End: b, Category: q.Category}
		matches := map[string]bool{}
		for _, buy := range ledger.Purchases {
			if q.Category != "" && categories[buy.BudgetID] != q.Category {
				continue
			}
			matches[buy.ID] = true
			if buy.Use >= a && buy.Use <= b {
				if buy.Amount > math.MaxInt64-row.Purchases {
					return Selection{}, ErrCandidate
				}
				row.Purchases += buy.Amount
				row.Count++
			}
		}
		if p.Cards != nil {
			for _, item := range p.Cards.Items {
				if !matches[item.ID] {
					continue
				}
				if item.Use >= a && item.Use <= b {
					row.Used += item.Amount
					if item.Payment > b {
						row.Later += item.Amount
					}
				}
				if item.Payment >= a && item.Payment <= b {
					row.Due += item.Amount
					row.DueCount++
					if item.Use < a {
						row.Earlier += item.Amount
					}
					if item.Confidence == "estimated" {
						row.EstimatedDue += item.Amount
					}
				}
			}
		}
		if mix {
			row.Mix, err = s.paymentMix(row, categories, payments)
			if err != nil {
				return Selection{}, err
			}
		}
		r.Spending = append(r.Spending, row)
	}
	return r, nil
}
