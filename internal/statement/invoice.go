package statement

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Invoice は会員画面と締め済み明細を照合した後の請求候補。個々の購入は出金にしない。
type Invoice struct {
	Service, Card, Payment                                        string
	MissingUse, MissingAmount, SkipCount, Changed, PendingPayment int
	SkipYen                                                       int64
	ScreenVerified                                                bool
	Amount                                                        int64
	Count, Refunds, PriorPayments                                 int
}

const invoiceHeader = "invoice,card,payment,amount,count,refunds,prior_payments\n"

var errInvoice = errors.New("確定明細と請求情報の日付・件数・金額・入金区分を確認してください")

func (r Run) checkInvoice(v Invoice) bool {
	_, err := time.Parse(time.DateOnly, v.Payment)
	return v.Service == r.Service && err == nil && v.Payment >= r.From && v.Payment <= r.Through && v.Card == r.Alias && alias.MatchString(r.Alias) &&
		v.Amount >= 0 && v.Amount <= 999999999 && v.Count > 0 && v.Count <= 1000 && v.Refunds >= 0 && v.Refunds <= v.Count && v.PriorPayments >= 0 && v.PriorPayments <= v.Count-v.Refunds
}

func (v Invoice) csv(service string) string {
	if service == "myjcb" {
		row := fmt.Sprintf("%s,%s,%s,%d,%d,%d,%d,%d,%t,%d,%d,%d\n", service, v.Card, v.Payment, v.Amount, v.Count, v.Refunds, v.MissingUse, v.MissingAmount, v.ScreenVerified, v.SkipCount, v.SkipYen, v.Changed)
		if v.PendingPayment > 0 {
			return jcbPendingHeader + strings.TrimSuffix(row, "\n") + "," + strconv.Itoa(v.PendingPayment) + "\n"
		}
		return jcbHeader + row
	}
	return invoiceHeader + fmt.Sprintf("%s,%s,%s,%d,%d,%d,%d\n", service, v.Card, v.Payment, v.Amount, v.Count, v.Refunds, v.PriorPayments)
}

func (t Transfer) Invoice() (*Invoice, error) {
	if strings.HasPrefix(t.CSV, jcbHeader) || strings.HasPrefix(t.CSV, jcbPendingHeader) {
		return t.jcbInvoice()
	}
	if !strings.HasPrefix(t.CSV, invoiceHeader) {
		return nil, nil
	}
	if t.Report.Service != "amex" {
		return nil, errInvoice
	}
	fields := strings.Split(strings.TrimSuffix(strings.TrimPrefix(t.CSV, invoiceHeader), "\n"), ",")
	if len(fields) != 7 {
		return nil, errInvoice
	}
	v := Invoice{Service: fields[0], ScreenVerified: true, Card: fields[1], Payment: fields[2]}
	v.Amount, _ = strconv.ParseInt(fields[3], 10, 64)
	v.Count, _ = strconv.Atoi(fields[4])
	v.Refunds, _ = strconv.Atoi(fields[5])
	v.PriorPayments, _ = strconv.Atoi(fields[6])
	if !t.Report.checkInvoice(v) || v.csv(t.Report.Service) != t.CSV {
		return nil, errInvoice
	}
	return &v, nil
}
