package consult

import (
	"fmt"
	"strings"
	"time"
)

// InvoiceComparison は請求総額同士を比較する。口座の実出金や購入実績と合算しない。
type InvoiceComparison struct {
	Month              string
	Current, Reference *BundlePayment
	Delta              *int64 `json:",omitempty"`
	Reason             string `json:",omitempty"`
	AllocationChanged  bool   `json:",omitempty"`
}

func (s Snapshot) invoiceComparison(q Query) (Selection, error) {
	start, end, e := dates(q.Start, q.End)
	if e != nil || q.Start < s.since() || strings.TrimSpace(q.Category) == "" {
		return Selection{}, ErrCandidate
	}
	from := month(start)
	monthly := q.Kind == "invoice_month_change"
	// 前月比の先頭月は比較元。指定範囲より前の金額を取り出さない。
	if monthly {
		from = from.AddDate(0, 1, 0)
		if from.After(end) {
			return Selection{}, ErrCandidate
		}
	}
	bills := map[string]Bill{}
	for _, b := range s.Schedule.Bills {
		if b.Card != q.Category || b.Payment < q.Start || b.Payment > q.End {
			continue
		}
		if _, e := time.Parse(time.DateOnly, b.Payment); e != nil || b.Amount < 0 {
			return Selection{}, ErrSchedule
		}
		k := b.Payment[:7]
		if _, ok := bills[k]; ok {
			return Selection{}, ErrSchedule
		}
		bills[k] = b
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	for d := from; !d.After(end); d = d.AddDate(0, 1, 0) {
		row := InvoiceComparison{Month: d.Format("2006-01")}
		if b, ok := bills[row.Month]; !ok {
			row.Reason = "照会範囲に請求なし"
		} else {
			row.Current = &BundlePayment{b.Payment, b.Amount, b.Confirmed}
			if monthly {
				if prior, ok := bills[d.AddDate(0, -1, 0).Format("2006-01")]; ok {
					row.Reference = &BundlePayment{prior.Payment, prior.Amount, prior.Confirmed}
				} else {
					row.Reason = "照会範囲に前月の請求なし"
				}
			} else {
				prev, ok := s.Schedule.BillHistory[billKey(b)]
				switch {
				case !ok:
					row.Reason = "前回の記録なし"
				case prev.First:
					row.Reason = "初回登録"
				case prev.Payment < q.Start || prev.Payment > q.End:
					row.Reason = "前回の引落日は照会範囲外"
				default:
					if _, e := time.Parse(time.DateOnly, prev.Payment); e != nil || prev.Payment[:7] != row.Month || prev.Amount < 0 {
						return Selection{}, ErrSchedule
					}
					row.Reference = &BundlePayment{prev.Payment, prev.Amount, prev.Confirmed}
					row.AllocationChanged = prev.AllocationChanged
				}
			}
			if row.Reference != nil {
				delta := row.Current.Amount - row.Reference.Amount
				row.Delta = &delta
			}
		}
		r.InvoiceComparisons = append(r.InvoiceComparisons, row)
	}
	return r, nil
}

func (v InvoiceComparison) Description(monthly bool) string {
	describe := func(p *BundlePayment) string {
		level := "見込み"
		if p.Confirmed {
			level = "確定"
		}
		return fmt.Sprintf("%s 引落 %d円（%s）", p.Payment, p.Amount, level)
	}
	if v.Current == nil {
		return v.Month + "　" + v.Reason + "。"
	}
	if v.Reference == nil || v.Delta == nil {
		return describe(v.Current) + "。" + v.Reason + "。差額は不明です。"
	}
	label := "前回比"
	if monthly {
		label = "前月比"
	}
	change := fmt.Sprintf("%+d円", *v.Delta)
	if *v.Delta == 0 {
		change = "0円"
	}
	detail := describe(v.Reference) + " → " + describe(v.Current) + "。" + label + " " + change + "。"
	if v.AllocationChanged {
		detail += "継続利用の内訳を変更。"
	}
	return detail
}

// 回答と根拠欄で同じ比較軸と金額を示す。
func (r Selection) InvoiceDescription(monthly bool) string {
	var text strings.Builder
	if monthly {
		text.WriteString("前の暦月の請求額と比較します。")
	} else {
		text.WriteString("同じ引落月の前回登録額と比較します。")
	}
	for _, row := range r.InvoiceComparisons {
		text.WriteString("\n" + row.Description(monthly))
	}
	return text.String()
}
