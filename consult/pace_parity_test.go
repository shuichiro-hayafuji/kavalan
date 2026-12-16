package consult

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// 9e0bda2で取得した480条件の目標、期間と推移を比較する。
func TestPaceParity(t *testing.T) {
	h := sha256.New()
	for _, date := range []string{"2031-01-31", "2032-01-31", "2032-02-29", "2032-12-31"} {
		at, _ := time.Parse(time.DateOnly, date)
		day := func(i int) string { return at.AddDate(0, 0, -i).Format(time.DateOnly) }
		for _, offsets := range [][]int{{}, {0, 7}, {0, 3, 6}, {0, 1, 7}, {6, 8, 13}, {7, 9, 15}, {0, 13, 27}, {0, 13, 28}} {
			for _, slope := range []int{-250, -1, 0, 125, 10000} {
				for _, aim := range []int{0, 59000, 61000} {
					b := &Book{}
					b.daily.weights = map[string]int{}
					b.daily.goals = map[string]HealthGoal{day(9): {Mode: "loss", Aim: 48000}, day(1): {Mode: "loss", Aim: aim}, day(-1): {Mode: "loss", Aim: 51000}}
					for _, i := range offsets {
						b.daily.weights[day(i)] = 60000 + i*slope
					}
					got, e := b.Health(date)
					if e != nil || got.Effective != day(1) || got.Goal.Aim != aim {
						t.Fatal(date, e)
					}
					if e = json.NewEncoder(h).Encode(got); e != nil {
						t.Fatal(e)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "6c16c42216f5f4357af9e6ee73f7acc5af375960067d93fd511463cde31da38e" {
		t.Fatal(got)
	}
}
