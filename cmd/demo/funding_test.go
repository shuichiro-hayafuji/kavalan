package main

import (
	"context"
	"testing"
)

func TestDemoFunding(t *testing.T) {
	s := sample()
	for _, tc := range []struct {
		q    string
		want int64
	}{
		{"副業はいつまでにいくら必要？", 5200},
		{"日用品の5,200円を5月10日払いにしたら副業は？", 2300},
		{"食費の5200円を3月20日払いにしたら副業は？", -1},
		{"日用品の9000円を5月10日払いにしたら副業は？", -1},
		{"日用品の5200円を5月32日払いにしたら副業は？", -1},
		{"副業で入金を登録して", -1},
	} {
		r, e := s.Discuss(context.Background(), tc.q, simulate)
		if e != nil || len(r.Proposals) > 0 {
			t.Fatal(tc, e)
		}
		if tc.want < 0 {
			if len(r.Funding) != 0 {
				t.Fatal(tc)
			}
			continue
		}
		if len(r.Funding) != 1 || r.Funding[0].Proposed.Total != tc.want {
			t.Fatal(tc, r.Text)
		}
	}
}
