package domain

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

type BudgetTotals struct{ Limit, Spent, Remaining int64 }

type PaymentHistory struct {
	Since      string
	Linked     map[string]string
	Payments   map[string]Entry
	Budgets    []Budget
	Purchases  []Purchase
	Categories map[string]string
}

// Mix はCheckAllocationsで支払元ごとの割り当てを確認した台帳を集計する。
func (s PaymentHistory) Mix(start, end, through, category string) (*PaymentMix, error) {
	m := &PaymentMix{}
	if category != "" {
		// 期間を切り取った照会や重複予算に月全体の残額を混ぜない。
		var found *Budget
		for i, b := range s.Budgets {
			if b.Category != category || b.End < start || b.Start > end {
				continue
			}
			if found != nil || b.Start != start || b.End != end {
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
		if p.Use < start || p.Use > through || category != "" && s.Categories[p.BudgetID] != category {
			continue
		}
		if p.Amount <= 0 {
			return nil, ErrPurchase
		}
		later := p.Use > end
		if !later {
			switch p.Method {
			case "debit":
				if p.Amount > math.MaxInt64-m.Debit {
					return nil, ErrPurchase
				}
				m.Debit += p.Amount
			case "charge":
				if p.Amount > math.MaxInt64-m.Charge {
					return nil, ErrPurchase
				}
				m.Charge += p.Amount
			case "atm":
				if p.Amount > math.MaxInt64-m.ATM {
					return nil, ErrPurchase
				}
				m.ATM += p.Amount
			}
		}
		if p.Method != "charge" && p.Method != "atm" {
			continue
		}
		id := PaymentID(s.Linked, p.PaymentID)
		f, ok := s.Payments[id]
		if !ok {
			return nil, ErrPurchase
		}
		if f.Date < start {
			if !later {
				if p.Amount > math.MaxInt64-m.Prior {
					return nil, ErrPurchase
				}
				m.Prior += p.Amount
			}
			continue
		}
		if category != "" || f.Date > end {
			continue
		}
		if m.Transfers == nil {
			m.Transfers = &TransferTotals{}
		}
		v := m.Transfers
		// 1件の資金移動を複数回の購入に使える。購入額は毎回、移動額は一度だけ数える。
		if later {
			if p.Amount > math.MaxInt64-v.Later {
				return nil, ErrPurchase
			}
			v.Later += p.Amount
		}
		assigned := &v.ChargeAssigned
		if p.Method == "atm" {
			assigned = &v.ATMAssigned
		}
		if p.Amount > math.MaxInt64-*assigned {
			return nil, ErrPurchase
		}
		*assigned += p.Amount
		if seen[id] {
			continue
		}
		seen[id] = true
		if f.Yen == nil || *f.Yen >= 0 || *f.Yen == math.MinInt64 || -(*f.Yen) > math.MaxInt64-total {
			return nil, ErrPurchase
		}
		n := -*f.Yen
		total += n
		v.Count++
		if p.Method == "atm" {
			v.ATM += n
		} else {
			v.Charge += n
		}
		if f.Date < s.Since || f.Included {
			v.Excluded += n
		} else if f.Confidence == "estimated" {
			v.Estimated += n
		}
	}
	if v := m.Transfers; v != nil {
		// 照会範囲外の購入に使った分は特定しない。差額から手元残高は求められない。
		if v.ChargeAssigned > v.Charge || v.ATMAssigned > v.ATM {
			return nil, ErrPurchase
		}
		v.ChargeUnmatched = v.Charge - v.ChargeAssigned
		v.ATMUnmatched = v.ATM - v.ATMAssigned
	}
	return m, nil
}
