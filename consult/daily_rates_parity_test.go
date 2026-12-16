package consult

import (
	"crypto/sha256"
	"fmt"
	"math"
	"testing"
	"time"
)

// 73dfb48 と区間、余力の表示、予算相談の文言を比較する。
func TestDailyRatesParity(t *testing.T) {
	h := sha256.New()
	for _, start := range []string{"2032-02-28", "2031-12-31", "2032-04-15"} {
		from, _ := time.Parse(time.DateOnly, start)
		for _, days := range []int{1, 2, 3, 15, 28, 29, 30, 31, 365} {
			to := from.AddDate(0, 0, days-1)
			for _, total := range []int64{0, 1, 2, 13, 27, 29, 30, 31, 32, 364, 366, math.MaxInt64} {
				r := dailyRates(from, to, total)
				msg, err := dailyBreakdown(start, to.Format(time.DateOnly), total)
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(h, "%v %s %s\n", r, dailySummary(r), msg)
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "8d6687b368f15bdc4a4f13eda07ffe0add04f915add78f6090850ceb7208240c" {
		t.Fatal(got)
	}
}
