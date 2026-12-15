package consult

import "math"

// PaymentMix の購入額と口座からの資金移動は同じ金額を含むため合算しない。
type PaymentMix struct {
	Debit, Charge, ATM, Prior int64
	Transfers                 *TransferTotals `json:",omitempty"`
	Budget                    *BudgetTotals   `json:",omitempty"`
}

type TransferTotals struct {
	Charge, ATM, Excluded, Estimated int64
	Count                            int
}

func (s Snapshot) paymentMix(row SpendingSummary, categories map[string]string, payments map[string]Fact) (*PaymentMix, error) {
	m := &PaymentMix{}
	if row.Category != "" {
		// 期間を切り取った照会や重複予算に月全体の残額を混ぜない。
		var found *Budget
		for i, b := range s.Budgets {
			if b.Category != row.Category || b.End < row.Start || b.Start > row.End {
				continue
			}
			if found != nil || b.Start != row.Start || b.End != row.End {
				found = nil
				break
			}
			found = &s.Budgets[i]
		}
		if found != nil {
			m.Budget = &BudgetTotals{found.Limit, found.Spent, found.Limit - found.Spent}
		}
	}
	seen := map[string]bool{}
	var total int64
	for _, p := range s.Purchases {
		if p.Use < row.Start || p.Use > row.End || row.Category != "" && categories[p.BudgetID] != row.Category {
			continue
		}
		switch p.Method {
		case "debit":
			m.Debit += p.Amount
			continue
		case "charge":
			m.Charge += p.Amount
		case "atm":
			m.ATM += p.Amount
		default:
			continue
		}
		id := s.paymentID(p.PaymentID)
		f := payments[id]
		if f.Date < row.Start {
			m.Prior += p.Amount
			continue
		}
		// 他の費目にも使える移動総額は全費目の照会に限り、支払元単位で一度だけ返す。
		if row.Category != "" || seen[id] {
			continue
		}
		seen[id] = true
		if f.Yen == nil || *f.Yen >= 0 || *f.Yen == math.MinInt64 || -(*f.Yen) > math.MaxInt64-total {
			return nil, ErrCandidate
		}
		n := -*f.Yen
		total += n
		if m.Transfers == nil {
			m.Transfers = &TransferTotals{}
		}
		v := m.Transfers
		v.Count++
		if p.Method == "atm" {
			v.ATM += n
		} else {
			v.Charge += n
		}
		if f.Date < s.since() || s.Evidence[id].Included {
			v.Excluded += n
		} else if f.Confidence == "estimated" {
			v.Estimated += n
		}
	}
	return m, nil
}
