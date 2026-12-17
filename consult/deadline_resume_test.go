package consult

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestDeadlineResume(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "trial", Category: "記録の原文", Date: "2032-02-15", Yen: yen(-14), Confidence: "unknown"})
	before := clone(s)
	for _, questions := range [][]string{
		{"未確認の内訳は？", "2月16日まで", "2月15日まで", expenseNeed, "2032-02-14までの未確認の内訳", expenseNeed},
		{expenseNeed, "2月14日まで", "未確認の内訳は？", "2月15日", expenseNeed},
	} {
		ask := budgetAsker(t, s)
		st := &questionStore{version: s.Version}
		th := &Thread{id: "id", sessions: st}
		original := &Thread{}
		restore := func() *Thread {
			b := Book{state: s, sessions: st, threads: map[string]*Thread{}}
			r, err := b.restoreThread("id")
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		for _, chat := range []*Thread{th, original} {
			ask(chat, 0, "残高を比較", cardSteps(t, `{"Query":{"Kind":"period_cash","Start":"2032-02-13","End":"2032-02-14"}}`, `{"Query":{"Kind":"period_cash","Start":"2032-02-13","End":"2032-02-15"}}`, `{"Answer":"回答"}`))
		}
		for i, q := range questions {
			rev := uint64(i + 1)
			want := ask(original, rev, q, nil)
			got := ask(restore(), rev, q, nil)
			if !reflect.DeepEqual(want, got) || strings.Contains(string(st.data), "記録の原文") {
				t.Fatal(q, want.Text, got.Text)
			}
		}
		ask(restore(), st.turn, "別の相談です。予定を確認", func(_ context.Context, turn Turn) (string, error) {
			if len(turn.Previous) != 0 {
				t.Fatal("別相談")
			}
			return `{"Answer":"確認します"}`, nil
		})
		if len(restore().balance.Ends) != 0 {
			t.Fatal("期限を引き継いでいます")
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("家計の変更")
	}
}
