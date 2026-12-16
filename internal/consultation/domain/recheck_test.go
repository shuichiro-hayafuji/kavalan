package domain

import (
	"testing"
	"time"
)

func TestRecheckUntil(t *testing.T) {
	now := time.Date(2032, 2, 29, 23, 59, 0, 0, time.UTC)
	end := now.Add(15 * time.Minute)
	for _, tc := range []struct{ expiry, want time.Time }{
		{time.Time{}, end}, {now, now}, {now.Add(-time.Second), now.Add(-time.Second)}, {end, end}, {end.Add(time.Hour), end}, {now.Add(time.Second), now.Add(time.Second)},
	} {
		if got := RecheckUntil(now, tc.expiry); !got.Equal(tc.want) {
			t.Fatal(got, tc.want)
		}
	}
}
