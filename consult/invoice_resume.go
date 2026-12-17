package consult

import "github.com/shuichiro-hayafuji/kavalan/internal/consultation/domain"

// 金額や差額は持ち越さない。月の一部だけを指定した場合も、元の範囲で照会し直す。
type invoiceQuestion struct {
	Queries []Query
	Pending string
}

func (c invoiceContext) question() *invoiceQuestion {
	if len(c.spans) == 0 {
		return nil
	}
	v := &invoiceQuestion{Pending: c.pending}
	for _, span := range c.spans {
		v.Queries = append(v.Queries, span.original)
	}
	return v
}

func (v *invoiceQuestion) restore(s Snapshot) (invoiceContext, error) {
	var c invoiceContext
	if v == nil {
		return c, nil
	}
	if len(v.Queries) == 0 || len(v.Queries) > domain.MaxSteps {
		return c, ErrRecovery
	}
	for _, q := range v.Queries {
		if q.Kind != "invoice_revision" && q.Kind != "invoice_month_change" {
			return invoiceContext{}, ErrRecovery
		}
		r, err := s.Select(q)
		if err != nil || len(r.InvoiceComparisons) == 0 {
			return invoiceContext{}, ErrRecovery
		}
		c.record(s, q, r.InvoiceComparisons)
	}
	if len(c.spans) != len(v.Queries) {
		return invoiceContext{}, ErrRecovery
	}
	if v.Pending != "" {
		if _, ok := c.spans[0].change(v.Pending); !ok || len(c.spans) < 2 {
			return invoiceContext{}, ErrRecovery
		}
		c.pending = v.Pending
	}
	return c, nil
}
