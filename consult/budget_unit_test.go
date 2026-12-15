package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestBudgetUnit(t *testing.T) {
	s := fixture()
	old := clone(s)
	var th Thread
	_, e := th.Discuss(t.Context(), s, 0, "日額", cardSteps(t, `{"DailyPreview":{"Version":"v1","BudgetID":"f","Yen":3}}`, `{"Answer":"回答"}`))
	if e != nil {
		t.Fatal(e)
	}
	for i, tc := range []struct {
		q     string
		limit int64
		daily bool
	}{
		{"では、４円なら？", 21, true},
		{"期間総額を22円にして", 22, false},
		{"じゃあ23円だと？", 23, false},
		{"日額5円", 25, true},
		{"総額4円", -1, false},
		{"24円", 24, false},
		{"総額35円", -1, false},
		{"それなら36円なら？", 36, false},
		{"日額12345678円", -1, false},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || !r.LocalPreview {
			t.Fatal(tc, r.Text, e)
		}
		if tc.limit < 0 {
			if len(r.Proposals) > 0 {
				t.Fatal(tc, r.Text)
			}
			continue
		}
		if len(r.Proposals) != 1 {
			t.Fatal(tc, r.Text)
		}
		c := r.Proposals[0].Result
		if (c.Daily != nil) != tc.daily || len(c.Differences) != 1 || c.Differences[0].After != tc.limit || c.Differences[0].ID != "f" || !strings.Contains(r.Text, "利用済み5円") {
			t.Fatal(tc, r.Text, c.Differences)
		}
	}
	if !reflect.DeepEqual(s, old) {
		t.Fatal("試算で更新")
	}
}

func TestBudgetUnitOffset(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 72900,
		Facts:   []Fact{{"fixed", "固定費", "2032-03-27", yen(-13800), "confirmed"}},
		Budgets: []Budget{{"food", "食費", "2032-03-15", "2032-04-14", 34100, 0, "daily", ""}, {"home", "日用品", "2032-03-15", "2032-04-14", 8500, 0, "dated", "2032-03-15"}, {"social", "交際費", "2032-03-15", "2032-04-14", 21700, 0, "dated", "2032-03-15"}}}
	book, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := book.StartThread()
	th, _ := book.thread(id)
	_, e = th.Discuss(t.Context(), s, 0, "調整", cardSteps(t, `{"DailyPreview":{"Version":"v","BudgetID":"food","Yen":1200,"OffsetBudgetID":"social"}}`, `{"Answer":"調整案"}`))
	if e != nil {
		t.Fatal(e)
	}
	for i, tc := range []struct {
		q            string
		food, social int64
	}{
		{"では期間総額31001円なら？", 31001, 19599},
		{"32000円", 32000, 18600},
		{"日額1000円", 31000, 19600},
		{"総額31,001円", 31001, 19599},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || len(r.Proposals) != 1 {
			t.Fatal(tc, e, r.Text)
		}
		c := r.Proposals[0].Result
		if c.Impact.Proposed.Total != 0 || len(c.Differences) != 2 || c.Differences[0].After != tc.food || c.Differences[1].After != tc.social {
			t.Fatal(tc, r.Text, c.Differences)
		}
	}
	if !reflect.DeepEqual(book.Snapshot(), s) {
		t.Fatal("試算で変更")
	}
	if _, e = book.Adopt(Choice{id, "v", "op", 5, 1}); e != nil {
		t.Fatal(e)
	}
	after := book.Snapshot()
	s.Budgets[0].Limit = 31001
	s.Budgets[2].Limit = 19599
	if !reflect.DeepEqual(s.Budgets, after.Budgets) || !reflect.DeepEqual(s.Facts, after.Facts) {
		t.Fatal(after.Budgets)
	}
}

func TestBudgetUnitScope(t *testing.T) {
	s := fixture()
	p := Proposal{Input: Preview{Version: s.Version, Changes: []Change{{ID: "f", Limit: yen(23)}}}}
	r := Reply{Proposals: []Proposal{p}}
	u := s.unitOf(r)
	if u == nil || u.daily {
		t.Fatal(u)
	}
	for _, q := range []string{"日額1,23円", "食費以外は30円", "翌月32円", "残額20円", "1日"} {
		if _, next, e := s.reviseUnit(u, q); next != nil || e != nil {
			t.Fatal(q, next, e)
		}
	}
	for _, tc := range []Reply{{Proposals: []Proposal{p, p}}, {Rechecked: true, Proposals: r.Proposals}, {Proposals: r.Proposals, allocation: &AllocationRequest{}}} {
		if s.unitOf(tc) != nil {
			t.Fatal("条件を引き継げない案")
		}
	}
}
