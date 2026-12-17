package consult

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// 比較元の暦月を含めずに、実際に比較した引落月を保持する。
type invoiceSpan struct {
	original    Query
	card, kind  string
	first, last time.Time
	partial     bool
}
type invoiceContext struct {
	spans   []invoiceSpan
	pending string
}

func (c *invoiceContext) record(s Snapshot, q Query, rows []InvoiceComparison) {
	first, _ := time.Parse("2006-01", rows[0].Month)
	last, _ := time.Parse("2006-01", rows[len(rows)-1].Month)
	span := invoiceSpan{original: q, card: q.Category, kind: q.Kind, first: first, last: last}
	full, _ := span.query(s)
	span.partial = q.Start != full.Start || q.End != full.End
	if !slices.Contains(c.spans, span) {
		c.spans = append(c.spans, span)
	}
}

func (v invoiceSpan) query(s Snapshot) (Query, bool) {
	start := v.first
	if v.kind == "invoice_month_change" {
		start = start.AddDate(0, -1, 0)
	}
	if start.Format("2006-01") < s.since()[:7] || v.last.Format("2006-01") > s.End[:7] {
		return Query{}, false
	}
	return Query{Kind: v.kind, Category: v.card, Start: max(start.Format(time.DateOnly), s.since()), End: min(v.last.AddDate(0, 1, -1).Format(time.DateOnly), s.End)}, true
}

func (v invoiceSpan) change(raw string) (invoiceSpan, bool) {
	switch raw {
	case "前月比は", "前月比で比較":
		v.kind = "invoice_month_change"
	case "前回比は", "前回比で比較":
		v.kind = "invoice_revision"
	case "翌月は", "次の月は", "その次の月は":
		v.first = v.last.AddDate(0, 1, 0)
		v.last = v.first
	case "前月は", "前の月は", "その前の月は":
		v.last = v.first.AddDate(0, -1, 0)
		v.first = v.last
	default:
		return v, false
	}
	return v, true
}

func (r *Reply) invoiceChoices(s Snapshot) {
	if len(r.invoice.spans) != 1 {
		return
	}
	v := r.invoice.spans[0]
	if v.partial {
		return
	}
	for _, label := range []string{"前月比は？", "前回比は？", "翌月は？", "前月は？"} {
		next, _ := v.change(strings.TrimSuffix(label, "？"))
		if _, ok := next.query(s); ok && next != v {
			r.SpendingChoices = append(r.SpendingChoices, label)
		}
	}
}

func (c invoiceContext) follow(s Snapshot, raw string) (Reply, bool, error) {
	if len(c.spans) == 0 {
		return Reply{}, false, nil
	}
	raw = strings.TrimSpace(strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(raw, "では"), "じゃあ"), "、 "))
	r := Reply{Version: s.Version, LocalPreview: true, Sources: []Source{}}
	if c.pending != "" {
		for i, span := range c.spans {
			if raw == fmt.Sprintf("請求の比較%d", i+1) {
				raw = c.pending
				c = invoiceContext{spans: []invoiceSpan{span}}
				break
			}
		}
	}
	if _, ok := c.spans[0].change(raw); !ok {
		return Reply{}, false, nil
	}
	if len(c.spans) > 1 {
		c.pending = raw
		r.invoice = c
		r.Text = "どの請求の比較を続けますか？"
		for i, v := range c.spans {
			label := fmt.Sprintf("請求の比較%d", i+1)
			mode := "前回比"
			if v.kind == "invoice_month_change" {
				mode = "前月比"
			}
			r.Text += "\n" + label + "　" + v.card + " ・ " + sourcePeriod(v.first.Format("2006-01"), v.last.Format("2006-01")) + " ・ " + mode
			r.SpendingChoices = append(r.SpendingChoices, label)
		}
		return r, true, nil
	}
	v, _ := c.spans[0].change(raw)
	if v.partial {
		r.Text = "直前の照会は月の一部に限られています。引落月とカード名、比較の基準を指定してください。"
		return r, true, nil
	}
	q, ok := v.query(s)
	if !ok {
		r.invoice = c
		r.Text = "対象月または比較元の月が予測期間外です。直前の比較を基準に続けられます。"
		return r, true, nil
	}
	result, err := s.Select(q)
	if err != nil {
		return Reply{}, true, err
	}
	r.invoice.record(s, q, result.InvoiceComparisons)
	r.Sources = []Source{selectionSource(q, result)}
	r.Text = q.Category + "の請求を確認しました。" + r.Sources[0].Detail
	return r, true, nil
}
