package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

// PaymentMix の購入額と口座からの資金移動は同じ金額を含むため合算しない。
type PaymentMix struct {
	Debit, Charge, ATM, Prior int64
	Transfers                 *TransferTotals `json:",omitempty"`
	Budget                    *BudgetTotals   `json:",omitempty"`
}

type TransferTotals = domain.TransferTotals

func (s Snapshot) projectionPurchases() []domain.Purchase {
	purchases := make([]domain.Purchase, len(s.Purchases))
	for i, p := range s.Purchases {
		purchases[i] = domain.Purchase(p)
	}
	return purchases
}

func (s Snapshot) paymentHistory(categories map[string]string) domain.PaymentHistory {
	payments := make(map[string]domain.Entry, len(s.Facts))
	for _, f := range s.Facts {
		payments[f.ID] = domain.Entry{Fact: domain.Fact(f), Included: s.Evidence[f.ID].Included}
	}
	return domain.PaymentHistory{Since: s.since(), Linked: s.linked, Payments: payments, Budgets: s.projectionBudgets(), Purchases: s.projectionPurchases(), Categories: categories}
}

func paymentMix(history domain.PaymentHistory, row SpendingSummary, through string) (*PaymentMix, error) {
	m, err := history.Mix(row.Start, row.End, through, row.Category)
	if err != nil {
		return nil, ErrCandidate
	}
	return &PaymentMix{Debit: m.Debit, Charge: m.Charge, ATM: m.ATM, Prior: m.Prior, Transfers: m.Transfers, Budget: (*BudgetTotals)(m.Budget)}, nil
}
