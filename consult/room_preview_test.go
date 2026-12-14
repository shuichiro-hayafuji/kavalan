package consult

import (
	"context"
	"reflect"
	"testing"
)

func askRoom(_ context.Context, t Turn) (string, error) {
	if len(t.History) == 0 || t.Question == "複数" && len(t.History) == 1 {
		return `{"Room":{"Version":"v","BudgetID":"home"}}`, nil
	}
	return `{"Answer":"回答内の数字 9999円"}`, nil
}

func TestRoomPreview(t *testing.T) {
	for _, cash := range []int64{0, 10, 20, 40} {
		s := fundingFixture()
		s.Opening = cash
		before := clone(s)
		var th Thread
		a, e := th.Discuss(t.Context(), s, 0, "上限", askRoom)
		if e != nil || len(a.Rooms) != 1 || a.Rooms[0].Maximum != cash {
			t.Fatal(cash, e)
		}
		newer := s
		newer.Version = "changed"
		if _, e = th.Discuss(t.Context(), newer, 1, "この上限で試算して", nil); e != ErrStale {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, "この上限で試算して", nil)
		if e != nil || !r.LocalPreview || !reflect.DeepEqual(before, s) || r.Revision != 2 {
			t.Fatal(e)
		}
		if cash == 20 {
			if len(r.Proposals) != 0 {
				t.Fatal("no change")
			}
			continue
		}
		if len(r.Proposals) != 1 {
			t.Fatal(cash)
		}
		d := r.Proposals[0].Result.Differences
		if len(d) != 1 || d[0].ID != "home" || d[0].After != cash+3 || d[0].Before != 23 {
			t.Fatal(d)
		}
		again, e := th.Discuss(t.Context(), s, 2, "この上限で試算して", nil)
		if e != nil || len(again.Proposals) > 0 {
			t.Fatal(e)
		}
	}
}

func TestRoomPreviewRequiresUniqueRecentResult(t *testing.T) {
	for _, kind := range []string{"履歴なし", "複数", "不足", "別の質問"} {
		s := fundingFixture()
		if kind == "不足" {
			s.Facts[1].Yen = yen(-100)
		}
		var th Thread
		var revision uint64
		if kind != "履歴なし" {
			if _, e := th.Discuss(t.Context(), s, 0, kind, askRoom); e != nil {
				t.Fatal(e)
			}
			revision++
		}
		if kind == "別の質問" {
			if _, e := th.Discuss(t.Context(), s, 1, kind, func(context.Context, Turn) (string, error) { return `{"Answer":"別の回答"}`, nil }); e != nil {
				t.Fatal(e)
			}
			revision++
		}
		r, e := th.Discuss(t.Context(), s, revision, "その上限で試算して", nil)
		if e != nil || len(r.Proposals) != 0 || !r.LocalPreview {
			t.Fatal(kind, e)
		}
	}
}
