package consult

import (
	"fmt"
	"sort"
	"strings"
)

// InvoiceSummary は残高に反映される請求だけを返す。購入の自由記述や銀行情報は含めない。
type InvoiceSummary struct {
	PendingPayment                                  int   `json:",omitempty"`
	PostponementFee                                 int64 `json:",omitempty"`
	Payment, Confidence                             string
	Total, Assigned, Unassigned, Purchases, Pending int64
	Lines                                           []InvoiceLine
}
type InvoiceLine struct {
	Category          string
	Included, Pending int64
}

func (s Snapshot) invoiceSummaries(q Query) ([]InvoiceSummary, error) {
	if strings.TrimSpace(q.Category) == "" || q.Start < s.since() {
		return nil, ErrCandidate
	}
	o, err := s.Cashflow()
	if err != nil {
		return nil, err
	}
	var result []InvoiceSummary
	for _, entry := range o.Entries {
		bill := entry.Invoice
		if bill == nil || bill.Card != q.Category || bill.Payment < q.Start || bill.Payment > q.End {
			continue
		}
		v := InvoiceSummary{Payment: bill.Payment, Confidence: entry.Confidence, Total: bill.Total, Assigned: bill.Total - bill.Unassigned, Unassigned: bill.Unassigned}
		v.PostponementFee = bill.PostponementFee
		v.PendingPayment = bill.PendingPayment
		for _, part := range bill.Items {
			if part.Included == 0 {
				continue
			}
			if part.Payment == "" {
				v.Purchases += part.Included
			} else {
				v.Lines = append(v.Lines, InvoiceLine{Category: part.Label, Included: part.Included})
			}
		}
		// 未確認分は元の引落月に一度だけ紐づける。分割先の請求に重ねて表示しない。
		if o.CardRisk != nil {
			for _, p := range o.CardRisk.Charges {
				if p.Card == bill.Card && p.Payment[:7] == bill.Payment[:7] {
					v.Pending += p.Amount
					v.Lines = append(v.Lines, InvoiceLine{Category: p.Category, Pending: p.Amount})
				}
			}
		}
		result = append(result, v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Payment < result[j].Payment })
	return result, nil
}

// 画面の照会履歴でもモデルの回答とは独立して計算結果を確認できる。
func (v InvoiceSummary) Description() string {
	status := "見込み"
	if v.Confidence == "confirmed" {
		status = "確定"
	}
	msg := fmt.Sprintf("%sの請求は%d円（%s）です。内訳を登録済みの分は%d円、内訳が未登録の分は%d円です。", v.Payment, v.Total, status, v.Assigned, v.Unassigned)
	if v.PostponementFee > 0 {
		msg += fmt.Sprintf("登録済みの内訳に延期手数料の見込み%d円を含みます。", v.PostponementFee)
	}
	if v.Pending > 0 {
		msg += fmt.Sprintf("同じ引落月の利用で請求に含まれるか未確認の分が%d円あります。別の支出としては加えていません。", v.Pending)
	}
	if v.PendingPayment > 0 {
		msg += fmt.Sprintf("MyJCBのＣリ%d件は今回の支払額が空欄です。今後の支払日と金額は未確認です。", v.PendingPayment)
	}
	return msg
}

// InvoiceDetails は残高に反映した請求と、同じ月の未確認分を分ける。
func (r Selection) InvoiceDetails() string {
	if len(r.Invoices) == 0 {
		return "指定した条件で残高に反映する請求が見つかりません。支出がないとは限りません。カード名、引落期間、請求の登録状況を確認してください。"
	}
	var msg strings.Builder
	for _, v := range r.Invoices {
		msg.WriteString(v.Description())
		if v.Purchases > 0 {
			fmt.Fprintf(&msg, "購入実績の合計は%d円です。", v.Purchases)
		}
		for _, line := range v.Lines {
			if line.Pending > 0 {
				fmt.Fprintf(&msg, "%sは%d円が未確認です。", line.Category, line.Pending)
			} else {
				fmt.Fprintf(&msg, "%sは%d円を含みます。", line.Category, line.Included)
			}
		}
	}
	return msg.String()
}
