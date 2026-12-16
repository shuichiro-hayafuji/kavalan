package domain

// BillWindow は支払いを変更できる期間と、すでに残高や銀行明細に反映した請求を区別する。
type BillWindow struct {
	Start, End string
	Bills      []Bill
	Settled    map[string]bool
}

func (b Bill) Key() string {
	if len(b.Payment) != 10 {
		return ""
	}
	return "bill/" + b.Card + "/" + b.Payment[:7]
}

func (w BillWindow) movable(b Bill) bool {
	return b.Key() != "" && !b.Confirmed && b.Payment >= w.Start && b.Payment <= w.End && !w.Settled[b.Key()]
}

func (w BillWindow) MovableBills() []string {
	var ids []string
	for _, b := range w.Bills {
		if w.movable(b) {
			ids = append(ids, b.Key())
		}
	}
	return ids
}

// Postpone は移動後の請求だけを返し、購入日や元の台帳を変更しない。
func (w BillWindow) Postpone(p Purchase, from, to string, fee *int64) (Bill, Bill, error) {
	const limit = 999999999
	if fee == nil || *fee < 0 || *fee > limit || p.Method != "card" || p.PaymentID != from || p.Amount <= 0 || from == to {
		return Bill{}, Bill{}, ErrSchedule
	}
	var a, z Bill
	for _, b := range w.Bills {
		key := b.Key()
		if key == "" {
			return Bill{}, Bill{}, ErrSchedule
		}
		switch key {
		case from:
			a = b
		case to:
			z = b
		}
	}
	if !w.movable(a) || !w.movable(z) || a.Card != z.Card || a.Payment >= z.Payment || z.Amount < 0 || z.Amount > limit || p.Amount > a.Amount || p.Amount > limit-*fee-z.Amount {
		return Bill{}, Bill{}, ErrSchedule
	}
	a.Amount -= p.Amount
	z.Amount += p.Amount + *fee
	return a, z, nil
}
