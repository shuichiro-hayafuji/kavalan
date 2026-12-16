package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// 移行前の d9d44d9 と同じ順で、候補の根拠・確度と利用ごとの割当額も含めて照合する。
func TestScheduleParity(t *testing.T) {
	h := sha256.New()
	for _, first := range []string{"2031-11-30", "2031-12-31", "2032-01-15", "2032-02-29"} {
		for _, every := range []int{1, 2, 3, 6} {
			for _, later := range []int{0, 1, 2} {
				rules := []Series{
					{ID: "direct", Category: "月額", First: first, Every: every, Yen: -61, ByMonth: map[time.Month]int64{1: -97, 7: -97}},
					{ID: "pass", Category: "交通", First: first, Every: every, Card: "A", MonthsLater: later, PaymentDay: 31, Yen: -80},
					{ID: "moved", Category: "繰越", First: "2031-11-20", Every: 1, Card: "A", MonthsLater: 1, PaymentDay: 12, Yen: -17, Exceptions: map[string]Adjustment{"2031-11": {Payment: "2032-02-28"}, "2032-01": {Skip: true}}},
				}
				for _, included := range []map[string]int64{nil, {"moved/2031-11": 0}, {"moved/2031-11": 7}, {"moved/2031-11": 17}} {
					b := Bill{Card: "A", Payment: "2032-02-28", Amount: 72, Confirmed: included != nil, Included: included}
					plan, err := BuildSchedule("2032-01-01", "2032-07-31", rules, []Bill{b})
					if err != nil {
						t.Fatal(err)
					}
					if err := json.NewEncoder(h).Encode(plan); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "c8b2ef00182331c8719356594b59a1a8f3f279a1713822777b491077e1d0a2c5" {
		t.Fatal(got)
	}
}
