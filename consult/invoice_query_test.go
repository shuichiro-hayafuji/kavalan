package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestInvoiceQuery(t *testing.T) {
	s := splitInvoiceFixture(t)
	q := Query{"invoices", "2032-02-15", "2032-02-15", "A"}
	r, err := s.Select(q)
	if err != nil || len(r.Invoices) != 1 {
		t.Fatal(err, r)
	}
	v := r.Invoices[0]
	if v.Total != 40 || v.Assigned != 9 || v.Unassigned != 31 || v.Purchases != 4 || v.Pending != 20 || v.Confidence != "confirmed" ||
		!reflect.DeepEqual(v.Lines, []InvoiceLine{{"split", 5, 0}, {"review", 0, 20}}) {
		t.Fatal(v)
	}
	data, _ := json.Marshal(r)
	for _, private := range []string{"lunch", "bank", "debit", "2032-03", "extra", "food", "split/", "OtherBills"} {
		if strings.Contains(string(data), private) {
			t.Fatal(private, string(data))
		}
	}
	for _, card := range []string{"", "  "} {
		if _, err := s.Select(Query{"invoices", s.Start, s.End, card}); err == nil {
			t.Fatal("missing card")
		}
	}
	for _, other := range []Query{{"invoices", s.Start, s.End, "B"}, {"invoices", s.Start, "2032-02-14", "A"}} {
		if x, e := s.Select(other); e != nil || len(x.Invoices) != 0 {
			t.Fatal(x, e)
		}
	}
	s.AsOf = "2032-02-15T12:00:00+09:00"
	s.BalanceSource = "test"
	s.Evidence = map[string]Evidence{"bank": {Included: true}}
	s.ForecastStart = "2032-02-15"
	if x, e := s.Select(q); e != nil || len(x.Invoices) != 0 {
		t.Fatal("already in opening balance", x, e)
	}
}

func TestInvoiceFollowup(t *testing.T) {
	s := splitInvoiceFixture(t)
	before, _ := s.Cashflow()
	reply, err := s.Discuss(context.Background(), "請求の内訳", func(_ context.Context, turn Turn) (string, error) {
		switch len(turn.History) {
		case 0:
			return `{"Query":{"Kind":"invoices","Start":"2032-02-01","End":"2032-02-29","Category":"A"}}`, nil
		case 1:
			if !strings.Contains(turn.History[0].Result, `"Pending":20`) {
				t.Fatal(turn.History)
			}
			return `{"Query":{"Kind":"invoices","Start":"2032-03-01","End":"2032-03-31","Category":"A"}}`, nil
		default:
			var v Selection
			if json.Unmarshal([]byte(turn.History[1].Result), &v) != nil || len(v.Invoices) != 1 {
				t.Fatal(turn.History)
			}
			bill := v.Invoices[0]
			if bill.Pending != 0 || bill.Assigned != 10 || bill.Confidence != "estimated" || len(bill.Lines) != 1 || bill.Lines[0].Included != 10 {
				t.Fatal(bill)
			}
			return `{"Answer":"照会しました"}`, nil
		}
	})
	after, _ := s.Cashflow()
	if err != nil || !reflect.DeepEqual(before, after) || len(reply.Sources) != 2 || reply.Sources[0].FactQuery != nil || !strings.Contains(reply.Sources[0].Detail, "20円") || strings.Contains(reply.Sources[1].Detail, "未確認") {
		t.Fatal(err, reply)
	}
}
