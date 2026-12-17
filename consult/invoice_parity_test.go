package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 24c5f54 の比較軸、照会範囲、確度、差額、欠落理由を固定する。
func TestInvoiceParity(t *testing.T) {
	h := sha256.New()
	s := Snapshot{Version: "one", Start: "2031-12-01", End: "2032-03-15", Anchor: 15}
	for _, initial := range []bool{true, false} {
		for _, confirmed := range []bool{true, false} {
			for _, amount := range []int64{0, 7, 11} {
				s.Schedule = ScheduleData{Bills: []Bill{{Card: "A", Payment: "2031-12-21", Amount: 7}, {Card: "A", Payment: "2032-01-10", Amount: amount, Confirmed: confirmed}, {Card: "B", Payment: "2032-02-11", Amount: 15}}, BillHistory: map[string]BillRevision{"bill/A/2032-01": {Payment: "2032-01-07", Amount: 7, Confirmed: true, First: initial, AllocationChanged: true}}}
				for _, card := range []string{"A", "B", "C"} {
					for _, start := range []string{s.Start, "2031-12-22", "2032-01-08"} {
						for _, end := range []string{"2032-01-10", "2032-02-29", s.End} {
							for _, kind := range []string{"invoice_revision", "invoice_month_change"} {
								result, e := s.Select(Query{Kind: kind, Start: start, End: end, Category: card})
								if err := json.NewEncoder(h).Encode([]any{result, fmt.Sprint(e), result.InvoiceDescription(kind == "invoice_month_change")}); err != nil {
									t.Fatal(err)
								}
							}
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "2f1c465030c4d085d937fb9e778881306c1125773fe21d0f79e20e22adcfe9f0" {
		t.Fatal(got)
	}
}
