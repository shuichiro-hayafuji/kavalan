package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// d645229で採取した840条件の参考値、参照日、拒否理由と照合する。
func TestEstimateParity(t *testing.T) {
	h := sha256.New()
	at := time.Date(2032, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, mode := range []string{"loss", "maintain", "other"} {
		for _, height := range []int{1199, 1200, 2000, 2300, 2301} {
			for _, grams := range []int{0, 73999, 74000, 87999, 88000, 139999, 140000} {
				for _, age := range []int{0, 1, 6, 7} {
					day := at.AddDate(0, 0, -age).Format(time.DateOnly)
					b := &Book{}
					b.daily.revision = 7
					b.daily.weights = map[string]int{day: grams}
					goal := HealthGoal{Mode: "loss", Aim: 65000, HeightMM: 1700, Target: 2000, Burn: 2100}
					b.daily.goals = map[string]HealthGoal{day: goal}
					for _, rev := range []int{6, 7} {
						got, e := b.estimate(estimateInput{"2032-03-01", mode, height, rev})
						if rev == 6 && e != ErrStale {
							t.Fatal("revision")
						}
						if b.daily.revision != 7 || !reflect.DeepEqual(b.daily.weights, map[string]int{day: grams}) || !reflect.DeepEqual(b.daily.goals, map[string]HealthGoal{day: goal}) {
							t.Fatal("changed")
						}
						if err := json.NewEncoder(h).Encode(got); err != nil {
							t.Fatal(err)
						}
						fmt.Fprintln(h, e)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "b6ae04cfdaed0108e07bd0bd971931966672d646ad90e1feb4d342ebf209860e" {
		t.Fatal(got)
	}
}
