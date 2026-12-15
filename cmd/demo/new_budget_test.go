package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"strings"
	"testing"
)

func TestNewBudgetDemo(t *testing.T) {
	s := sample()
	full, err := s.Discuss(t.Context(), "未設定の食費を1日1,200円で試算", simulate)
	if err != nil || len(full.Proposals) > 0 || !strings.Contains(full.Text, "ありません") {
		t.Fatal(full.Text, err)
	}
	s.Budgets = s.Budgets[:len(s.Budgets)-6]
	missing, err := s.Discuss(t.Context(), "未設定の食費を1日1,200円で試算", simulate)
	if err != nil || len(missing.Proposals) > 0 || !strings.Contains(missing.Text, "2032年07月15日") {
		t.Fatal(missing.Text, err)
	}
	for _, tc := range []struct {
		question, mode string
		limit          int64
	}{
		{"2032年07月15日から未設定の食費を1日1,200円で試算", "rate", 37200},
		{"8月15日からの未設定の日用品を初日に一括３００円", "dated", 300},
		{"8月15日から未設定の交際費を総額200円", "daily", 200},
	} {
		var th consult.Thread
		r, e := th.Discuss(t.Context(), s, 0, tc.question, simulate)
		if e != nil || len(r.Proposals) != 1 {
			t.Fatal(tc.question, e, r.Text)
		}
		d := r.Proposals[0].Result.Differences[0]
		if d.New == nil || d.New.Mode != tc.mode || d.After != tc.limit {
			t.Fatal(d)
		}
	}
}

func TestGroupBudgetDemo(t *testing.T) {
	const q = "未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円"
	s := sample()
	s.Budgets = s.Budgets[:len(s.Budgets)-3]
	th := new(consult.Thread)
	a, err := th.Discuss(t.Context(), s, 0, q, simulate)
	if err != nil || len(a.Proposals) != 1 || len(a.Sources) != 4 {
		t.Fatal(a.Text, err)
	}
	r, err := th.Discuss(t.Context(), s, 1, "食費を維持して、日用品を6100円、交際費を12800円に", simulate)
	if err != nil || len(r.Proposals) != 1 || len(r.Funding) != 1 || !strings.Contains(r.Text, "交際費は17000円から12800円") {
		t.Fatal(r.Text, err)
	}
	d := r.Proposals[0].Result.Differences
	if len(d) != 3 || d[0].After != 34100 || d[1].After != 6100 || d[2].After != 12800 || d[1].New.Payment != "2032-08-15" || d[2].New.Payment != d[1].New.Payment {
		t.Fatal(d)
	}
	s = sample()
	s.Budgets = s.Budgets[:len(s.Budgets)-2]
	if r, e := s.Discuss(t.Context(), q, simulate); e != nil || len(r.Proposals) != 0 {
		t.Fatal(r.Text, e)
	}
	s.Budgets = s.Budgets[:12]
	if r, e := s.Discuss(t.Context(), q, simulate); e != nil || len(r.Proposals) != 0 || !strings.Contains(r.Text, "2件") {
		t.Fatal(r.Text, e)
	}
	if r, e := s.Discuss(t.Context(), "8月15日から"+q, simulate); e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].Start != "2032-08-15" {
		t.Fatal(r.Text, e)
	}
}

func TestGroupPeriodFollowup(t *testing.T) {
	s := sample()
	s.Budgets = s.Budgets[:12]
	th := new(consult.Thread)
	r, e := th.Discuss(t.Context(), s, 0, "未設定の食費を1日1,100円、日用品を初日に一括6,500円、交際費を初日に一括17,000円", simulate)
	if e != nil || len(r.DraftChoices) != 3 || r.DraftChoices[0] != "候補の全2期間で試算" {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, r.Revision, r.DraftChoices[0], simulate)
	if e != nil || len(r.Proposals) != 1 || len(r.Proposals[0].Result.Differences) != 6 {
		t.Fatal(r.Text, e)
	}
}

func TestBudgetHoldChat(t *testing.T) {
	s := sample()
	var th consult.Thread
	r, e := th.Discuss(t.Context(), s, 0, "未設定の交通費を4,800円で試算", simulate)
	if e != nil || len(r.DraftChoices) != 7 || !strings.Contains(r.Text, "確保") {
		t.Fatal(e, r.Text, r.DraftChoices)
	}
	p, e := th.Discuss(t.Context(), s, 1, r.DraftChoices[0], nil)
	if e != nil || len(p.Proposals) != 1 || len(p.Proposals[0].Result.Differences) != 6 {
		t.Fatal(e, p.Text)
	}
	for _, d := range p.Proposals[0].Result.Differences {
		if d.New.Mode != "hold" || d.After != 4800 || d.New.Payment != "" {
			t.Fatal(d)
		}
	}
}
