package consult

import (
	"math"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

// SpendingSummary は登録した購入の集計だけを返す。品名、カード名、明細IDは照会結果に含めない。
type SpendingSummary struct {
	Mix                                                *PaymentMix `json:",omitempty"`
	Start, End, Category                               string
	Purchases, Used, Later, Due, Earlier, EstimatedDue int64
	Count, DueCount                                    int
}

func (s Snapshot) spending(q Query) (Selection, error) {
	pair := q.Kind == "payment_mix_pair"
	period := pair || q.Kind == "spending_period" || q.Kind == "payment_mix_period"
	mix := pair || q.Kind == "payment_mix" || q.Kind == "payment_mix_period"
	if q.Category != "" && strings.TrimSpace(q.Category) == "" || period && q.Start != q.End {
		return Selection{}, ErrCandidate
	}
	ledger, err := s.Ledger()
	if err != nil {
		return Selection{}, err
	}
	// 2期をまとめて照会すると、翌期の購入だけに使った資金移動も元の期で集計できる。
	if period {
		for i, p := range ledger.Periods {
			if p.Start <= q.Start && q.Start <= p.End {
				q.Start = p.Start
				q.End = p.End
				if pair && i+1 < len(ledger.Periods) {
					q.End = ledger.Periods[i+1].End
				}
				break
			}
		}
	}
	categories := make(map[string]string)
	for _, b := range ledger.Budgets {
		categories[b.ID] = b.Category
	}
	var history domain.PaymentHistory
	if mix {
		history = s.paymentHistory(categories)
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	for _, p := range ledger.Periods {
		if p.Start > q.End || p.End < q.Start {
			continue
		}
		a, b := max(q.Start, p.Start), min(q.End, p.End)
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
			row.Mix, err = paymentMix(history, row, r.End)
			if err != nil {
				return Selection{}, err
			}
		}
		r.Spending = append(r.Spending, row)
	}
	return r, nil
}
