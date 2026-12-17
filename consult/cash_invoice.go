package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type CashInvoice = domain.CashInvoice
type InvoicePart = domain.InvoicePart

func (s Snapshot) invoices(plan Schedule, excluded map[string]string) map[string]*CashInvoice {
	return s.purchaseLedger().Invoices(plan.Lines, s.Schedule.BillHistory, excluded)
}
