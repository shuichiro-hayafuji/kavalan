package consult

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func beginPair(t *testing.T) (*Book, string, *Thread) {
	t.Helper()
	s := pairSample()
	s.ForecastStart = ""
	for i := range s.Budgets {
		s.Budgets[i].Mode = "daily"
	}
	s.Opening = 200
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "今月と翌月の食費を比べて", func(_ context.Context, t Turn) (string, error) {
		if len(t.History) == 0 {
			return `{"Query":{"Kind":"budget_pair","Category":"食費","Start":"2031-12-15","End":"2031-12-15"}}`, nil
		}
		return `{"Answer":"回答だけに含まれる金額は999円"}`, nil
	})
	if e != nil || r.PairPrompt != "month" || len(r.Proposals) > 0 {
		t.Fatal(r.Text, e)
	}
	return book, id, th
}

func TestPairPreviewConfirmation(t *testing.T) {
	b, id, th := beginPair(t)
	s := b.Snapshot()
	rev := uint64(1)
	ask := func(q string) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), s, rev, q, nil)
		if e != nil || !r.LocalPreview || !reflect.DeepEqual(b.Snapshot(), s) {
			t.Fatal(q, r.Text, e)
		}
		rev++
		return r
	}
	if r := ask("その金額なら？"); r.PairPrompt != "month" || len(r.Proposals) > 0 {
		t.Fatal(r.Text)
	}
	if r := ask("翌月だけ変更して"); len(r.Proposals) > 0 || !strings.Contains(r.Text, "予算総額") {
		t.Fatal(r.Text)
	}
	if r := ask("9円"); len(r.Proposals) > 0 || !strings.Contains(r.Text, "実績") {
		t.Fatal(r.Text)
	}
	if r := ask("９０円"); len(r.Proposals) > 0 || !strings.Contains(r.Text, "すでに") {
		t.Fatal(r.Text)
	}
	r := ask("８０円なら？")
	if len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].ID != "two" {
		t.Fatal(r.Text)
	}
	old := Choice{id, s.Version, "old", rev, 1}
	r = ask("75")
	if len(r.Proposals) != 1 || len(r.Proposals[0].Result.Differences) != 1 {
		t.Fatal(r.Text)
	}
	if _, e := b.Adopt(old); e != ErrStale {
		t.Fatal(e)
	}
	r = ask("その金額なら？")
	if len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].After != 75 {
		t.Fatal(r.Text)
	}
	choice := Choice{id, s.Version, "new", rev, 1}
	adopted, e := b.Adopt(choice)
	if e != nil || !reflect.DeepEqual(adopted.Current, r.Proposals[0].Result.Proposed) {
		t.Fatal("adoption", e)
	}
	after := b.Snapshot()
	s.Budgets[1].Limit = 75
	s.Version = adopted.Version
	if !reflect.DeepEqual(s, after) {
		t.Fatal("unrelated records changed")
	}
}
func TestPairPreviewPrompts(t *testing.T) {
	for _, tc := range []struct {
		questions []string
		id        string
		value     int64
	}{
		{[]string{"２，３００円なら？", "今月だけ変更して"}, "one", 2300},
		{[]string{"翌月の食費を1万円に"}, "two", 10000},
		{[]string{"来月だけ", "3,500円にして"}, "two", 3500},
		{[]string{"今月は150円に", "翌月も同じ金額に"}, "two", 150},
	} {
		b, _, th := beginPair(t)
		for i, q := range tc.questions {
			r, e := th.Discuss(t.Context(), b.Snapshot(), uint64(i+1), q, nil)
			if e != nil {
				t.Fatal(q, e)
			}
			if i == len(tc.questions)-1 {
				if len(r.Proposals) != 1 {
					t.Fatal(q, r.Text)
				}
				d := r.Proposals[0].Result.Differences
				if len(d) != 1 || d[0].ID != tc.id || d[0].After != tc.value {
					t.Fatal(q, d)
				}
			}
		}
	}
}
func TestPairContextIsolation(t *testing.T) {
	b, _, th := beginPair(t)
	s := b.Snapshot()
	s.Version = "newer"
	if _, e := th.Discuss(t.Context(), s, 1, "翌月だけ変更して", nil); e != ErrStale {
		t.Fatal(e)
	}
	s = b.Snapshot()
	other := func(_ context.Context, _ Turn) (string, error) { return `{"Answer":"別の相談"}`, nil }
	for i, q := range []string{"翌月だけ変更して", "交際費はいくら使える？", "150円なら？"} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), q, other)
		if e != nil || r.LocalPreview != (i == 0) || len(r.Proposals) != 0 {
			t.Fatal(q, r.Text, e)
		}
	}
	for _, q := range []string{"翌月の交際費を120円に", "今月と翌月を150円に", "来月だけ200円減らして", "-300円", "1,20円", "100円にしないで", "1日120円"} {
		if _, ok := (pairContext{category: "食費", month: "翌月"}).parse(q); ok {
			t.Fatal(q)
		}
	}
}
