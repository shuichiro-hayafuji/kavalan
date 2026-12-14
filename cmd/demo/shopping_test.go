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
