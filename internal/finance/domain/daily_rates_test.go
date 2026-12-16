package domain

import (
	"math"
	"testing"
	"time"
)

func TestDailyRateConservation(t *testing.T) {
	from := time.Date(2032, 2, 28, 0, 0, 0, 0, time.UTC)
	for days := 1; days <= 366; days++ {
		to := from.AddDate(0, 0, days-1)
		for _, total := range []int64{0, 1, int64(days - 1), int64(days), int64(days + 1), math.MaxInt64} {
			rates := DailyRates(from, to, total)
			if len(rates) < 1 || len(rates) > 2 {
				t.Fatal(rates)
			}
			next := from
			var sum int64
			for i, r := range rates {
				if r.Days < 1 || r.Start != next.Format(time.DateOnly) || r.Yen < 0 || i > 0 && rates[i-1].Yen-r.Yen != 1 {
					t.Fatal(rates)
				}
				next = next.AddDate(0, 0, r.Days)
				if r.End != next.AddDate(0, 0, -1).Format(time.DateOnly) {
					t.Fatal(rates)
				}
				sum += r.Yen * int64(r.Days)
			}
			if sum != total || !next.Equal(to.AddDate(0, 0, 1)) {
				t.Fatal(total, rates)
			}
		}
	}
}
