package consult

import "math"

// PaymentMix の購入額と口座からの資金移動は同じ金額を含むため合算しない。
type PaymentMix struct {
	Debit, Charge, ATM, Prior int64
	Transfers                 *TransferTotals `json:",omitempty"`
	Budget                    *BudgetTotals   `json:",omitempty"`
}

type TransferTotals struct {
	ChargeAssigned, ATMAssigned      int64
	ChargeUnmatched, ATMUnmatched    int64
	Charge, ATM, Excluded, Estimated int64
	Count                            int
	Later                            int64 `json:",omitempty"`
}

func (s Snapshot) paymentMix(row SpendingSummary, through string, categories map[string]string, payments map[string]Fact) (*PaymentMix, error) {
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
		if p.Use < row.Start || p.Use > through || row.Category != "" && categories[p.BudgetID] != row.Category {
			continue
		}
		later := p.Use > row.End
		if !later {
			switch p.Method {
			case "debit":
				m.Debit += p.Amount
			case "charge":
				m.Charge += p.Amount
			case "atm":
				m.ATM += p.Amount
			}
		}
		if p.Method != "charge" && p.Method != "atm" {
			continue
		}
		id := s.paymentID(p.PaymentID)
		f := payments[id]
		if f.Date < row.Start {
			if !later {
				m.Prior += p.Amount
			}
			continue
		}
		if row.Category != "" || f.Date > row.End {
			continue
		}
		if m.Transfers == nil {
			m.Transfers = &TransferTotals{}
		}
		v := m.Transfers
		// 1件の資金移動を複数回の購入に使える。購入額は毎回、移動額は一度だけ数える。
		if later {
			if p.Amount > math.MaxInt64-v.Later {
				return nil, ErrCandidate
			}
			v.Later += p.Amount
		}
		assigned := &v.ChargeAssigned
		if p.Method == "atm" {
			assigned = &v.ATMAssigned
		}
		if p.Amount <= 0 || p.Amount > math.MaxInt64-*assigned {
			return nil, ErrCandidate
		}
		*assigned += p.Amount
		if seen[id] {
			continue
		}
		seen[id] = true
		if f.Yen == nil || *f.Yen >= 0 || *f.Yen == math.MinInt64 || -(*f.Yen) > math.MaxInt64-total {
			return nil, ErrCandidate
		}
		n := -*f.Yen
		total += n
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
	if v := m.Transfers; v != nil {
		// 照会範囲外の購入に使った分は特定しない。差額から手元残高は求められない。
		if v.ChargeAssigned > v.Charge || v.ATMAssigned > v.ATM {
			return nil, ErrCandidate
		}
		v.ChargeUnmatched = v.Charge - v.ChargeAssigned
		v.ATMUnmatched = v.ATM - v.ATMAssigned
	}
	return m, nil
}
