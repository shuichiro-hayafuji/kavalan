package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

// 295ae38 で取得した192条件の試算を照合する。
func TestRoomParity(t *testing.T) {
	h := sha256.New()
	for _, mode := range []string{"hold", "dated", "daily"} {
		for _, cash := range []int64{0, 1, 2, 5, 11, 17, 22, 33} {
			for _, spent := range []int64{0, 7, 20, 21} {
				for _, delta := range []int64{0, -14} {
					s := fundingFixture()
					s.Opening = cash
					b := &s.Budgets[0]
					b.Mode = mode
					b.Spent = spent
					b.End = "2032-02-19"
					b.Payment = ""
					if mode == "dated" {
						b.Payment = "2032-03-01"
					}
					if delta != 0 {
						s.Facts = append(s.Facts, Fact{ID: "extra", Category: "test", Date: s.Start, Yen: yen(delta), Confidence: "confirmed"})
					}
					before := clone(s)
					r, err := s.SpendingLimit(RoomRequest{s.Version, b.ID})
					if err != nil || !reflect.DeepEqual(before, s) {
						t.Fatal(mode, cash, spent, delta, err)
					}
					if err = json.NewEncoder(h).Encode(r); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "3c68fbc324a853e890eecae860f97333dc6940522b3db575d8d7b3fc6682f9f0" {
		t.Fatal(got)
	}
}
