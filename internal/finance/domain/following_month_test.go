package domain

import "testing"

func TestFollowingMonth(t *testing.T) {
	for _, tc := range []struct {
		date string
		day  int
		want string
	}{
		{"2032-01-29", 0, "2032-02-29"}, {"2031-01-29", 0, ""}, {"2032-01-31", 29, "2032-02-29"},
		{"2032-01-31", 0, ""}, {"2031-12-15", 0, "2032-01-15"}, {"9999-12-01", 1, ""}, {"bad", 1, ""},
	} {
		got, err := FollowingMonth(tc.date, tc.day)
		if got != tc.want || tc.want == "" && err != ErrFollowingMonth || tc.want != "" && err != nil {
			t.Fatal(tc, got, err)
		}
	}
}
