package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"strings"
	"testing"
)

func TestRecurringChat(t *testing.T) {
	s := sample()
	s.Schedule.Rules = []consult.Series{{ID: "subscription", Category: "動画", First: "2032-03-20", Every: 1, Yen: -20, Last: "2032-04-14"}}
	for _, q := range []string{"今月と翌月の固定費を比べて", "来月の動画の月額サービスの増減理由は？", "4月15日を含む期間の継続支出の内訳"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Proposals) != 0 || len(r.Sources) == 0 || !strings.Contains(r.Text, "利用終了") || !strings.Contains(r.Text, "決済-20円") || !strings.Contains(r.Sources[len(r.Sources)-1].Detail, "動画") {
			t.Fatal(q, e, r.Text)
		}
	}
	r, e := s.Discuss(t.Context(), "今月の固定費が増えたのはなぜ？", simulate)
	if e != nil || !strings.Contains(r.Text, "比較できません") {
		t.Fatal(e, r.Text)
	}
}
