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

func TestDelayDiscussion(t *testing.T) {
	s := sample()
	for _, q := range []string{"4月15日の給与が4月16日に遅れたら副業はいくら必要？", "4月15日の給与が入らなかったら、副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Sources) != 2 || r.Sources[0].Scope != "給与 ・ 2032-04-15" || len(r.Funding) != 1 || r.Funding[0].Proposed.Total <= r.Funding[0].Current.Total || len(r.Proposals) > 0 {
			t.Fatal(q, r, e)
		}
	}
	for _, q := range []string{"給与が遅れたら副業はいくら必要？", "4月15日の賞与が入らなかったら副業はいくら必要？", "4月15日の給与が4月14日に遅れたら副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Funding) > 0 || r.Text == "" {
			t.Fatal(q, r, e)
		}
	}
}

func TestFundingWithoutEstimatedIncome(t *testing.T) {
	s := sample()
	for _, q := range []string{"確定入金だけなら副業はいくら必要？", "見込み入金をすべて除くと副業はいくら必要？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Funding) != 1 || len(r.Sources) != 1 || r.Funding[0].ExcludedCount != 5 || r.Funding[0].Current.Total != 5200 || r.Funding[0].Proposed.Total != 395700 || len(r.Proposals) != 0 {
			t.Fatal(q, e, r.Text)
		}
	}
	ordinary, e := s.Discuss(t.Context(), "副業はいくら必要？", simulate)
	if e != nil || len(ordinary.Funding) != 1 || ordinary.Funding[0].ExcludeEstimatedIncome || ordinary.Funding[0].Proposed.Total != 5200 {
		t.Fatal(e, ordinary.Text)
	}
}
