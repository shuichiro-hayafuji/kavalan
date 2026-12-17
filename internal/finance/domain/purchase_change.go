package domain

import "math"

type PurchaseChange struct {
	SeparateBill bool
	PaymentDate  string
	Purchase     Purchase
	Distinct     bool
	Remove       bool
}

// ApplyPurchase は確認用の複製に適用する。エラー時は複製全体を破棄する。
func (s *PurchaseLedger) ApplyPurchase(c PurchaseChange) (int, error) {
	p := c.Purchase
	pos := -1
	for i, old := range s.Purchases {
		if old.ID == p.ID {
			pos = i
			continue
		}
		if !c.Remove && !c.Distinct && old.Use == p.Use && old.Amount == p.Amount {
			return 0, ErrPurchase
		}
	}
	if pos < 0 && c.Remove {
		return 0, ErrPurchase
	}
	if pos >= 0 {
		old := s.Purchases[pos]
		if !c.Remove && old == p {
			return 0, nil
		}
		if c.Remove && old != p {
			return 0, ErrPurchase
		}
		for i, b := range s.Budgets {
			if b.ID == old.BudgetID {
				s.Budgets[i].Spent -= old.Amount
			}
		}
		if c.Remove {
			s.Purchases = append(s.Purchases[:pos], s.Purchases[pos+1:]...)
			return 1, nil
		}
	}
	if p.Amount <= 0 {
		return 0, ErrPurchase
	}
	for i, b := range s.Budgets {
		if b.ID == p.BudgetID {
			if b.Spent > math.MaxInt64-p.Amount {
				return 0, ErrPurchase
			}
			s.Budgets[i].Spent += p.Amount
			if pos >= 0 {
				s.Purchases[pos] = p
			} else {
				s.Purchases = append(s.Purchases, p)
			}
			return 1, nil
		}
	}
	return 0, ErrPurchase
}

// PreparePayment は購入専用の出金のみを作成・訂正・削除する。
// CSVや請求から参照した出金には触れない。
func (s *PurchaseLedger) PreparePayment(c PurchaseChange) (int, error) {
	p := c.Purchase
	id := "purchase/" + p.ID
	pos := -1
	for i, f := range s.Facts {
		if f.ID == id {
			pos = i
			break
		}
	}
	if c.Remove || p.PaymentID != id {
		if pos < 0 {
			return 0, nil
		}
		s.Facts = append(s.Facts[:pos], s.Facts[pos+1:]...)

		return 1, nil
	}
	if p.Amount <= 0 {
		return 0, ErrPurchase
	}
	date, confidence := p.Use, "confirmed"
	switch p.Method {
	case "card":
		date, confidence = c.PaymentDate, "estimated"
		if len(date) != 10 {
			return 0, ErrPurchase
		}
		if !c.SeparateBill {
			for _, b := range s.Bills {
				if len(b.Payment) != 10 {
					return 0, ErrSchedule
				}
				if b.Payment >= p.Use && b.Payment[:7] == date[:7] {
					return 0, ErrPurchase
				}
			}
		}
	case "debit":
	default:
		return 0, ErrPurchase
	}
	value := -p.Amount
	f := Fact{ID: id, Date: date, Category: p.Label, Yen: &value, Confidence: confidence}
	if pos >= 0 {
		old := s.Facts[pos]
		if SamePayment(old, f) && old.Category == f.Category && old.Confidence == f.Confidence {
			return 0, nil
		}
	}
	for _, other := range s.Facts {
		if other.ID != id && SamePayment(other, f) && !PotentialCSV(other) && !c.Distinct {
			return 0, ErrPurchase
		}
	}
	if pos < 0 {
		s.Facts = append(s.Facts, f)
	} else {
		s.Facts[pos] = f
	}
	return 1, nil
}
