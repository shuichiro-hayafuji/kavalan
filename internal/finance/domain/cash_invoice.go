package domain

// CashInvoice の金額は内訳表示用の正数。残高には請求のFactだけを使う。
type CashInvoice struct {
	Previous          *BillRevision `json:",omitempty"`
	Confirmed         bool
	PendingPayment    int   `json:",omitempty"`
	PostponementFee   int64 `json:",omitempty"`
	Card, Payment     string
	Total, Unassigned int64
	Items             []InvoicePart
}

type InvoicePart struct {
	Label, Use, Payment, Reason     string
	Included, OtherBills, Remaining int64
}

func (s PurchaseLedger) Invoices(lines []BillAllocation, history map[string]BillRevision, excluded map[string]string) map[string]*CashInvoice {
	result := map[string]*CashInvoice{}
	for _, b := range s.Bills {
		month := b.Payment[:7]
		id := PaymentID(s.Linked, "bill/"+b.Card+"/"+month)
		inv := &CashInvoice{Card: b.Card, Payment: b.Payment, Total: b.Amount, Unassigned: b.Amount, Items: []InvoicePart{}}
		inv.Confirmed = b.Confirmed
		if prev, ok := history[b.Key()]; ok {
			inv.Previous = &prev
		}
		inv.PostponementFee = s.Fees[b.Key()]
		inv.PendingPayment = s.PendingPayments[b.Key()]
		inv.Unassigned -= inv.PostponementFee
		for _, l := range lines {
			n := b.Included[l.Key]
			if l.Card != b.Card || (n == 0 && (l.Payment[:7] != month || l.Remaining == 0)) {
				continue
			}
			part := InvoicePart{Label: l.Category, Use: l.Use, Payment: l.Payment, Included: n, OtherBills: l.Covered - n, Remaining: -l.Remaining}
			if l.Remaining != 0 {
				part.Reason = excluded["fact/"+PaymentID(s.Linked, "series/"+l.Key)]
				if l.Review {
					part.Reason = "請求に含まれるか未確認のため、残りは別途計上していません"
				}
			}
			inv.Items = append(inv.Items, part)
			inv.Unassigned -= n
		}
		result[id] = inv
	}
	for _, p := range s.Purchases {
		if inv := result[PaymentID(s.Linked, p.PaymentID)]; inv != nil && p.Method == "card" {
			inv.Items = append(inv.Items, InvoicePart{Label: p.Label, Use: p.Use, Included: p.Amount})
			inv.Unassigned -= p.Amount
		}
	}
	return result
}
