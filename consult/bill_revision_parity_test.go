package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// bc977d5 で延期後に請求を訂正した48条件。保存した履歴と手数料を比較する。
func TestBillRevisionParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for i := range 48 {
		b := mixedCardBook(t)
		q := ScheduleInput{Version: b.Snapshot().Version, Postpone: &Postpone{"soap", "bill/A/2032-02", "bill/A/2032-03", yen(int64(i % 3))}}
		r, e := b.ReviewSchedule(q)
		if e != nil || r.ID == "" {
			t.Fatal(i, e)
		}
		if _, e = b.Import(ConfirmImport{r.ID, r.Version, "postpone"}); e != nil {
			t.Fatal(e)
		}
		s := b.Snapshot()
		bill := s.Schedule.Bills[1]
		if i/3%2 == 1 {
			bill.Payment = "2032-03-19"
		}
		if i/6%2 == 1 {
			bill.Amount++
		}
		if i/12%2 == 1 {
			bill.Confirmed = true
		}
		if i/24%2 == 1 {
			bill.Included["video/2032-02"]--
		}
		change, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Bills: []Bill{bill}})
		if e != nil {
			t.Fatal(i, e)
		}
		if change.ID != "" {
			if _, e = b.Import(ConfirmImport{change.ID, change.Version, "correction"}); e != nil {
				t.Fatal(e)
			}
		}
		data := b.Snapshot().Schedule
		if e = enc.Encode([]any{r.BillDifferences, change.BillDifferences, data.BillHistory, data.PostponementFees}); e != nil {
			t.Fatal(e)
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "3e312b4485fdd2848f48ba96688ac1dad0f428a53786d1bfd1ec87e1efd92fea" {
		t.Fatal(got)
	}
}
