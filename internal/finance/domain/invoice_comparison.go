package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrInvoiceRange = errors.New("カード請求の照会範囲が不正です")

type BillPayment struct {
	Payment   string
	Amount    int64
	Confirmed bool
}

// InvoiceComparison は請求総額同士を比較する。口座の実出金や購入実績と合算しない。
type InvoiceComparison struct {
	Month              string
	Current, Reference *BillPayment
	Delta              *int64 `json:",omitempty"`
	Reason             string `json:",omitempty"`
	AllocationChanged  bool   `json:",omitempty"`
}

// CompareInvoices は前回登録との比較と前月比で同じ引落日の範囲を使う。
func (w Window) CompareInvoices(records []Bill, history map[string]BillRevision, card, first, last string, monthly bool) ([]InvoiceComparison, error) {
	start, end, e := Dates(first, last)
	if e != nil || first < w.Start || last > w.End || strings.TrimSpace(card) == "" {
		return nil, ErrInvoiceRange
	}
	from := Month(start)

	// 前月比の先頭月は比較元。指定範囲より前の金額を取り出さない。
	if monthly {
		from = from.AddDate(0, 1, 0)
		if from.After(end) {
			return nil, ErrInvoiceRange
		}
	}
	bills := map[string]Bill{}
	for _, b := range records {
		if b.Card != card || b.Payment < first || b.Payment > last {
			continue
		}
		if _, e := time.Parse(time.DateOnly, b.Payment); e != nil || b.Amount < 0 {
			return nil, ErrSchedule
		}
		k := b.Payment[:7]
		if _, ok := bills[k]; ok {
			return nil, ErrSchedule
		}
		bills[k] = b
	}
	var rows []InvoiceComparison
	for d := from; !d.After(end); d = d.AddDate(0, 1, 0) {
		row := InvoiceComparison{Month: d.Format("2006-01")}
		if b, ok := bills[row.Month]; !ok {
			row.Reason = "照会範囲に請求なし"
		} else {
			row.Current = &BillPayment{b.Payment, b.Amount, b.Confirmed}
			if monthly {
				if prior, ok := bills[d.AddDate(0, -1, 0).Format("2006-01")]; ok {
					row.Reference = &BillPayment{prior.Payment, prior.Amount, prior.Confirmed}
				} else {
					row.Reason = "照会範囲に前月の請求なし"
				}
			} else {
				prev, ok := history[b.Key()]
				switch {
				case !ok:
					row.Reason = "前回の記録なし"
				case prev.First:
					row.Reason = "初回登録"
				case prev.Payment < first || prev.Payment > last:
					row.Reason = "前回の引落日は照会範囲外"
				default:
					if _, e := time.Parse(time.DateOnly, prev.Payment); e != nil || prev.Payment[:7] != row.Month || prev.Amount < 0 {
						return nil, ErrSchedule
					}
					row.Reference = &BillPayment{prev.Payment, prev.Amount, prev.Confirmed}
					row.AllocationChanged = prev.AllocationChanged
				}
			}
			if row.Reference != nil {
				delta := row.Current.Amount - row.Reference.Amount
				row.Delta = &delta
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
