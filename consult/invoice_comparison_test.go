package consult

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInvoiceComparisons(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2031-12-15", End: "2032-03-14", Anchor: 15, Schedule: ScheduleData{
		Bills: []Bill{
			{Card: "A", Payment: "2031-12-21", Amount: 40},
			{Card: "A", Payment: "2032-01-20", Amount: 50, Included: map[string]int64{"private-key": 1}},
			{Card: "A", Payment: "2032-03-01", Amount: 50},
			{Card: "private-card", Payment: "2032-02-01", Amount: 9999},
		}, BillHistory: map[string]BillRevision{
			"bill/A/2031-12": {First: true},
			"bill/A/2032-01": {Payment: "2032-01-15", Amount: 60, Confirmed: true, AllocationChanged: true},
		}}}
	q := Query{Start: s.Start, End: s.End, Category: "A", Kind: "invoice_revision"}
	read := func() []InvoiceComparison {
		t.Helper()
		r, e := s.Select(q)
		data, _ := json.Marshal(r)
		if e != nil || r.Version != "v" || strings.Contains(string(data), "private") || strings.Contains(string(data), "9999") {
			t.Fatal(e, string(data))
		}
		return r.InvoiceComparisons
	}
	a := read()
	if len(a) != 4 || a[0].Reason != "初回登録" || a[1].Delta == nil || *a[1].Delta != -10 || !a[1].Reference.Confirmed || !a[1].AllocationChanged || a[2].Current != nil || a[3].Reason != "前回の記録なし" {
		t.Fatal(a)
	}
	q.Kind = "invoice_month_change"
	b := read()
	if len(b) != 3 || b[0].Delta == nil || *b[0].Delta != 10 || b[0].Reference.Payment != "2031-12-21" || b[0].AllocationChanged || b[1].Delta != nil || b[2].Delta != nil || b[2].Reason == "" {
		t.Fatal(b)
	}
	q.Start = "2031-12-22"
	if read()[0].Reference != nil {
		t.Fatal("範囲外の前月")
	}
	q.Start = "2032-01-16"
	q.End = "2032-01-31"
	if _, e := s.Select(q); e == nil {
		t.Fatal("比較元の月の指定なし")
	}
	q.Kind = "invoice_revision"
	if row := read()[0]; row.Reference != nil || row.Delta != nil || row.Reason != "前回の引落日は照会範囲外" {
		t.Fatal(row)
	}
	q.Start = "2032-01-01"
	s.Schedule.Bills[1].Amount = 60
	if row := read()[0]; row.Delta == nil || *row.Delta != 0 || !strings.Contains(row.Description(false), "前回比 0円") {
		t.Fatal(row)
	}
	q.Category = " "
	if _, e := s.Select(q); e == nil {
		t.Fatal("空のカード名")
	}
}
