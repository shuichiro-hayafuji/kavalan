package consult

import (
	"fmt"
	"strings"

	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

type InvoiceComparison domain.InvoiceComparison

func (s Snapshot) invoiceComparison(q Query) (Selection, error) {
	rows, err := s.projectionWindow().CompareInvoices(s.Schedule.Bills, s.Schedule.BillHistory, q.Category, q.Start, q.End, q.Kind == "invoice_month_change")
	if err == domain.ErrInvoiceRange {
		return Selection{}, ErrCandidate
	}
	if err != nil {
		return Selection{}, err
	}
	r := Selection{Version: s.Version, Start: q.Start, End: q.End}
	for _, row := range rows {
		r.InvoiceComparisons = append(r.InvoiceComparisons, InvoiceComparison(row))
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
