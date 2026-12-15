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
