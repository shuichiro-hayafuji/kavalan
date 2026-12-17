package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// 144a6b9 の応答と控除対象を固定し、支払い判定・収入除外の移行後も比較する。
func TestStopParity(t *testing.T) {
	h := sha256.New()
	for _, s := range []Snapshot{stopIncomeSample(t), togetherSample(t), stopSample(t), stopSample(t, Bill{Card: "c", Payment: "2032-02-12", Amount: 15, Confirmed: true, Included: map[string]int64{"private/2032-01": 5}}), stopSample(t, Bill{Card: "c", Payment: "2032-02-12", Amount: 15, Confirmed: true})} {
		for _, opening := range []int64{0, 3, 60} {
			s.Opening = opening
			for _, cutoff := range []string{"2031-12-30", "2031-12-31", "2032-01-15", "2032-02-12", "2032-03-31", "2032-04-13"} {
				for _, names := range [][]string{{"動画"}, {"Audio 2"}, {"動画", "Audio 2"}, {"動画", "動画"}} {
					result, err := s.stopCategories(names, cutoff, s.End)
					if err != nil {
						t.Fatal(err)
					}
					if err := json.NewEncoder(h).Encode([]any{result, result.Stop.omit}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "3c6e44b27d79208770a0b078da62ef74dfb91dfade5e74db7033caf96483c2f2" {
		t.Fatal(got)
	}
}
