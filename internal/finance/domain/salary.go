package domain

// SalaryPayments は照合済みの給与を入金明細に置き換え、残高に加える行だけを返す。
func (w Window) SalaryPayments(entries []Entry, linked map[string]string) []Fact {
	ids := map[string]bool{}
	for _, f := range entries {
		if f.Category == "給与" {
			ids[PaymentID(linked, f.ID)] = true
		}
	}
	var payments []Fact
	for _, f := range entries {
		if !ids[f.ID] || f.Linked || f.Included || f.Confidence == "unknown" || f.Yen == nil || *f.Yen <= 0 || f.Date < w.Start || f.Date > w.End {
			continue
		}
		payments = append(payments, f.Fact)
	}
	return payments
}
