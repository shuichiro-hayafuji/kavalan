package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 63f7539 の確認結果を固定。生成した候補IDだけを有無に置き換える。
func TestScheduleUpdateParity(t *testing.T) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for i := range 144 {
		s := Snapshot{Version: "v", Start: "2032-01-15", End: "2032-04-14", Opening: 200, Anchor: 15}
		b, e := NewBook(s)
		if e != nil {
			t.Fatal(e)
		}
		a := Series{ID: "a", Category: "月額", Card: "A", First: "2032-01-20", Last: "2032-03-20", Every: 1, MonthsLater: 1, PaymentDay: 10, Yen: -4}
		bill := Bill{Card: "A", Payment: "2032-02-10", Amount: 12}
		if i%2 == 1 {
			bill.Included = map[string]int64{}
		}
		base, e := b.ReviewSchedule(ScheduleInput{Version: "v", Rules: []Series{a, {ID: "b", Category: "別", First: "2032-01-16", Yen: -2, Every: 1}}, Bills: []Bill{bill, {Card: "A", Payment: "2032-03-10", Amount: 17}, {Card: "B", Payment: "2032-02-10", Amount: 11}}})
		if e != nil || base.ID == "" {
			t.Fatal(i, e)
		}
		if _, e = b.Import(ConfirmImport{base.ID, "v", "base"}); e != nil {
			t.Fatal(e)
		}
		switch i / 2 % 3 {
		case 0:
			bill.Included = nil
		case 1:
			bill.Included = map[string]int64{}
		case 2:
			bill.Included = map[string]int64{"a/2032-01": 3}
		}
		bill.Confirmed = i/6%2 == 1
		bill.Amount += int64(i / 12 % 2)
		if i/24%2 == 1 {
			bill.Payment = "2032-02-12"
		}
		next := ScheduleInput{Version: b.Snapshot().Version, Bills: []Bill{bill}}
		switch i / 48 {
		case 1:
			a.Yen = -5
			next.Rules = []Series{a}
		case 2:
			next.Bills = append(next.Bills, Bill{Card: "B", Payment: "2032-04-10", Amount: 6})
		}
		r, e := b.ReviewSchedule(next)
		if e != nil {
			t.Fatal(i, e)
		}
		r.Version = "current"
		if r.ID != "" {
			r.ID = "candidate"
		}
		if e = enc.Encode(r); e != nil {
			t.Fatal(e)
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "3b1a6930b0a8194a430989a8329de26e7039eb3fea09c2ce286cf63d98838326" {
		t.Fatal(got)
	}
}
