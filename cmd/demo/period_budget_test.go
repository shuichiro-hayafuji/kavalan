package main

import (
	"github.com/shuichiro-hayafuji/kavalan/consult"
	"reflect"
	"strings"
	"testing"
)

func TestPeriodConversation(t *testing.T) {
	s := sample()
	s.Budgets[0].Spent = 500
	old := sample()
	old.Budgets[0].Spent = 500
	var th consult.Thread
	for i, tc := range []struct {
		q, text      string
		food, social int64
	}{
		{"食費は残り３０，５０２円、足りなければ交際費で調整", "利用済み500円を加えた期間総額は31002円", 31002, 20098},
		{"30503円", "残り30503円", 31003, 20097},
		{"食費の期間総額を31,001円にして交際費で調整", "残りは30501円", 31001, 20099},
		{"31002円", "期間総額31002円", 31002, 20098},
	} {
		r, err := th.Discuss(t.Context(), s, uint64(i), tc.q, simulate)
		if err != nil || len(r.Proposals) != 1 || !strings.Contains(r.Text, tc.text) || r.LocalPreview != (i%2 == 1) {
			t.Fatal(tc, err, r.Text)
		}
		c := r.Proposals[0].Result
		if len(c.Differences) != 2 || c.Differences[0].After != tc.food || c.Differences[1].After != tc.social || c.Impact.Proposed.Total != 0 || !reflect.DeepEqual(old, s) {
			t.Fatal(tc, c.Differences, c.Impact.Proposed.Total)
		}
	}
}
func TestPeriodStart(t *testing.T) {
	s := sample()
	r, e := s.Discuss(t.Context(), "4月15日からの食費は残り30001円なら副業はいくら必要？", simulate)
	if e != nil || len(r.Proposals) != 1 || len(r.Sources) != 2 || !strings.Contains(r.Text, "2032-04-15は1001円") {
		t.Fatal(e, r.Text)
	}
	for _, q := range []string{"食費は残り-500円", "食費の残額1,00円", "4月16日からの食費は残り900円", "食費の残額12345678円", "食費は残り150円減らして"} {
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil || len(r.Proposals) > 0 {
			t.Fatal(q, e, r.Text)
		}
	}
}
