package main

import (
	"context"
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"strings"
	"testing"
)

func TestShoppingDemo(t *testing.T) {
	s := sample()
	s.Policies = map[string]string{"food": "外食は控える"}
	var thread consult.Thread
	q := "食費で外食に1200円使っていい？"
	for i, question := range []string{q, "今回だけ例外にして", q, "3月20日に食費で外食に1200円使っていい？カード引落は4月10日", q + "カード払い"} {
		reply, e := thread.Discuss(context.Background(), s, uint64(i), question, simulate)
		if e != nil {
			t.Fatal(e)
		}
		if i == 4 {
			if len(reply.Advice) != 0 || !strings.Contains(reply.Text, "引落日を指定") {
				t.Fatal(reply.Text)
			}
			continue
		}
		if len(reply.Advice) != 1 || len(reply.Proposals) > 0 || strings.Contains(reply.Text, "見送り") != (i != 1) {
			t.Fatal(reply.Text)
		}
		a := reply.Advice[0]
		if i == 3 {
			if a.Payment != "2032-04-10" || a.PaymentBalance >= 0 || a.Later != nil || !strings.Contains(reply.Text, "支払日") {
				t.Fatal(a)
			}
		} else if a.Later == nil || a.Later.PriorGap == 0 {
			t.Fatal("延期前の不足")
		}
	}
}

func TestCardUsePeriodScope(t *testing.T) {
	s := sample()
	s.Policies = map[string]string{"food": "利用月", "food1": "引落月"}
	for _, tc := range []struct{ q, scope, policy string }{
		{"4月14日に食費で1200円買う。カード引落は5月10日", "食費 ・ 2032-04-14", "利用月"},
		{"4月15日に食費で1200円買う。カード引落は5月10日", "食費 ・ 2032-04-15", "引落月"},
	} {
		r, e := s.Discuss(t.Context(), tc.q, simulate)
		if e != nil || len(r.Sources) != 2 || r.Sources[0].Scope != tc.scope || r.Sources[0].Title != "予算の検索" || len(r.Advice) != 1 || r.Advice[0].Policy != tc.policy || r.Advice[0].Payment != "2032-05-10" {
			t.Fatal(tc, r, e)
		}
	}
	for _, q := range []string{"食費で100円買う。カード払い", "食費と交際費で100円買う", "来月に食費で100円買う", "3月31日に食費で100円買う。カード引落は3月20日", "100円買う", "食費で0円買う"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Sources) != 0 || len(r.Advice) != 0 || r.Text == "" {
			t.Fatal(q, r, e)
		}
	}
}

func TestPolicyPauseAcrossAnchor(t *testing.T) {
	s := sample()
	s.DefaultPolicies = map[string]string{"食費": "外食を控える"}
	s.Policies = map[string]string{"food": "外食は控える"}
	s.PolicyWindows = []consult.PolicyWindow{{Category: "食費", Start: "2032-04-14", End: "2032-04-15", Pause: true}}
	for i, day := range []string{"4月13日", "4月14日", "4月15日", "4月16日"} {
		r, e := s.Discuss(t.Context(), day+"に食費で外食に1200円使っていい？カード引落は5月10日", simulate)
		paused := i == 1 || i == 2
		if e != nil || len(r.Advice) != 1 || strings.Contains(r.Text, "見送り") == paused || strings.Contains(r.Text, "休止") != paused || (r.Advice[0].Policy == "") != paused {
			t.Fatal(day, r.Text, e)
		}
	}
}

func TestMonthlyChangesAndFollowup(t *testing.T) {
	s := sample()
	s.DefaultPolicies = map[string]string{"食費": "通常", "日用品": "まとめ買い"}
	s.PolicyWindows = []consult.PolicyWindow{
		{Category: "食費", Start: "2032-04-14", End: "2032-04-15", Pause: true},
		{Category: "食費", Start: "2032-04-20", End: "2032-04-22", Text: "旅行中"},
		{Category: "食費", Start: "2032-05-15", End: "2032-05-22", Text: "範囲外"},
	}
	var chat consult.Thread
	for i, tc := range []struct{ q, expect, exclude, scope string }{
		{"翌月の食費の方針は？", "翌月の方針「旅行中」（2032-04-20〜2032-04-22）", "範囲外", "食費 ・ 2032-04-15〜2032-05-14"},
		{"では、4月15日は？", "対象日の方針は休止", "通常", "食費 ・ 2032-04-15"},
		{"４月１６日は？", "対象日の方針「通常」", "旅行中", "食費 ・ 2032-04-16"},
		{"4月20日の食費の方針は？", "対象日の方針「旅行中」", "通常", "食費 ・ 2032-04-20"},
		{"2032/04/20の日用品の予算は？", "まとめ買い", "旅行中", "日用品 ・ 2032-04-20"},
		{"4月14日と4月15日の食費の方針は？", "一つ指定", "通常", ""},
	} {
		r, e := chat.Discuss(t.Context(), s, uint64(i), tc.q, simulate)
		if e != nil || len(r.Proposals) != 0 || !strings.Contains(r.Text, tc.expect) || strings.Contains(r.Text, tc.exclude) {
			t.Fatal(i, r.Text, e)
		}
		if tc.scope == "" {
			if len(r.Sources) > 0 {
				t.Fatal(r.Sources)
			}
		} else if len(r.Sources) < 2 || r.Sources[len(r.Sources)-1].Scope != tc.scope {
			t.Fatal(r.Sources)
		}
		if i == 0 && (!strings.Contains(r.Text, "今月の方針は休止（2032-04-14）") || !strings.Contains(r.Text, "翌月の方針は休止（2032-04-15）") || !strings.Contains(r.Text, "2032-04-23〜2032-05-14")) {
			t.Fatal(r.Text)
		}
	}
}

func TestCompareBudgetPair(t *testing.T) {
	s := sample()
	s.Budgets[0].Spent = 1500
	s.Budgets[3].Limit = 32000
	s.DefaultPolicies = map[string]string{"食費": "食事を優先"}
	s.Policies = map[string]string{"food1": "翌月の方針"}
	for _, q := range []string{"今月と翌月の食費を比べて", "食費の予算と実績、来月と今月でどう違う？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.BudgetPairs) != 1 || len(r.Proposals) != 0 || len(r.Sources) != 2 || r.Sources[1].Title != "今月と翌月の予算比較" {
			t.Fatal(r, e)
		}
		p := r.BudgetPairs[0]
		if p.Current.Remaining != 32600 || p.Next.Remaining != 32000 || p.Delta.Remaining != -600 || p.Current.Policies[0].Text != "食事を優先" || p.Next.Policies[0].Text != "翌月の方針" {
			t.Fatal(p)
		}
	}
	for _, q := range []string{"今月と翌月の食費と交際費の予算は？", "今月と再来月の食費の予算は？", "今月と翌月の予算は？", "翌月の食費の方針は？"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.BudgetPairs) > 0 || len(r.Proposals) > 0 {
			t.Fatal(q, e)
		}
	}
}

func TestFundingAfterBudgetPreview(t *testing.T) {
	s := sample()
	var th consult.Thread
	p, e := th.Discuss(t.Context(), s, 0, "食費は維持して、交際費を14800円に", simulate)
	if e != nil || len(p.Proposals) != 1 {
		t.Fatal(p.Text, e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "食費を維持したまま、この案だと副業はいくら必要？", nil)
	if e != nil || len(r.Funding) != 1 || !strings.Contains(r.Text, "食費は維持") || !strings.Contains(r.Text, "一時的に") || len(r.Funding[0].Proposed.DebitRisks) == 0 || r.Funding[0].Proposed.Total != 0 || r.Funding[0].Current.Total != 5200 {
		t.Fatal(r.Text, e)
	}
	if len(r.Proposals) != 1 || len(r.Proposals[0].Result.Differences) != 1 || r.Proposals[0].Result.Differences[0].Category != "交際費" {
		t.Fatal("wrong scope")
	}
	var daily consult.Thread
	d, e := daily.Discuss(t.Context(), s, 0, "食費を1日1,200円にして交際費で調整", simulate)
	if e != nil || len(d.Proposals) != 1 || d.Proposals[0].Result.Daily.Offset == nil {
		t.Fatal(d.Text, e)
	}
	f, e := daily.Discuss(t.Context(), s, 1, "副業はいつまでにいくら必要？", nil)
	if e != nil || len(f.Funding) != 1 || len(f.Proposals) != 1 || f.Proposals[0].Result.Daily.Offset == nil || f.Funding[0].Proposed.Total != d.Proposals[0].Result.Impact.Proposed.Total {
		t.Fatal(f.Text, e)
	}
}
