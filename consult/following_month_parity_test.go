package consult

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// 2f20a5e の日付、月末の扱いとエラーを比較する。
func TestFollowingMonthParity(t *testing.T) {
	h := sha256.New()
	for _, year := range []int{1900, 2000, 2031, 2032, 9999} {
		for month := 1; month <= 12; month++ {
			for _, day := range []int{1, 28, 29, 30, 31} {
				date := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
				for _, target := range []int{-1, 0, 1, 28, 29, 30, 31, 32} {
					got, e := FollowingMonth(date, target)
					fmt.Fprintln(h, date, target, got, e)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "b888f5d6b33a763b15dcd27b804abbbfaba1c7cc996eadbc624d9c6275a2247d" {
		t.Fatal(got)
	}
}
