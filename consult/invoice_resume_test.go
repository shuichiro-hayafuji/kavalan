package consult

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInvoiceResume(t *testing.T) {
	s := splitInvoiceFixture(t)
	a := Query{Kind: "invoice_revision", Start: "2032-02-01", End: "2032-02-29", Category: "A"}
	b := Query{Kind: "invoice_month_change", Start: s.Start, End: s.End, Category: "A"}
	pending := invoiceQuestion{Queries: []Query{a, b}, Pending: "前回比は"}
	c, e := pending.restore(s)
	if e != nil {
		t.Fatal(e)
	}
	r, ok, e := c.follow(s, "請求の比較2")
	if e != nil || !ok || len(r.Sources) != 1 || r.Sources[0].Scope != "A ・ 2032-03-01〜2032-03-31" {
		t.Fatal(e, r)
	}
	payload, _ := json.Marshal(r.invoice.question())
	if strings.Contains(string(payload), "Amount") || strings.Contains(string(payload), "Delta") {
		t.Fatal("stored result")
	}
	a.Start = "2032-02-10"
	partial, err := (&invoiceQuestion{Queries: []Query{a}}).restore(s)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok, e := partial.follow(s, "翌月は"); e != nil || !ok || !strings.Contains(r.Text, "月の一部") || len(r.Sources) != 0 {
		t.Fatal("partial", e)
	}
	for _, q := range []invoiceQuestion{{}, {Queries: []Query{a, a}}, {Queries: []Query{a}, Pending: "翌月は"}, {Queries: []Query{a, b}, Pending: "確認"}, {Queries: []Query{{Kind: "facts"}}}, {Queries: []Query{{Kind: "invoice_revision", Start: "2031-01-01", End: s.End, Category: "A"}}}} {
		if _, e := q.restore(s); e != ErrRecovery {
			t.Fatal(q, e)
		}
	}
}
