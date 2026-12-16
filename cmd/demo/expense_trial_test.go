package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"strings"
	"testing"
)

func TestCompareExpenseStep(t *testing.T) {
	s := sample()
	for _, q := range []string{"4月5日に宿泊費を5万円か3万円払うなら、4月14日まで資金は足りる？", "４月５日に旅行費を５０，０００円と３００００円使うなら４月１４日までの残高は？"} {
		var th consult.Thread
		r, e := th.Discuss(t.Context(), s, 0, q, simulate)
		if e != nil || len(r.Sources) != 2 || len(r.Proposals) != 0 || !strings.Contains(r.Text, "-55200円") || !strings.Contains(r.Text, "-35200円") {
			t.Fatal(r.Text, e)
		}
		r, e = th.Discuss(t.Context(), s, 1, "2万円なら？", nil)
		if e != nil || !r.LocalPreview || !strings.Contains(r.Text, "2032-04-14の日末残高は-5200円から-25200円") {
			t.Fatal(r.Text, e)
		}
	}
	for _, q := range []string{"4月5日に宿泊費を5万円か5万円払うなら、4月14日まで資金は足りる？", "4月5日に宿泊費を0円か5万円払うなら、4月14日まで資金は足りる？", "4月15日に宿泊費を1万円か5万円払うなら、4月14日まで資金は足りる？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Sources) > 0 || !strings.Contains(r.Text, "指定してください") {
			t.Fatal(e, r.Text)
		}
	}
}
