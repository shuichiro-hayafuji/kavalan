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
		Facts:   []Fact{{ID: "fixed", Category: "固定費", Date: "2032-03-27", Yen: yen(-13800), Confidence: "confirmed"}},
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
		{"残り31,001円", 31001, 19599},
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
	if u == nil || u.kind != periodLimit {
		t.Fatal(u)
	}
	for _, q := range []string{"日額1,23円", "食費以外は30円", "翌月32円", "残額を20円減らす", "1日"} {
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

func TestRemainingConversation(t *testing.T) {
	s := fixture()
	s.Budgets = s.Budgets[:1]
	s.Facts = nil
	var th Thread
	_, err := th.Discuss(t.Context(), s, 0, "試算", cardSteps(t, `{"DailyPreview":{"Version":"v1","BudgetID":"f","Yen":3}}`, `{"Answer":"案"}`))
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		q, explain string
		limit      int64
		expected   []int64
	}{
		{"では残りを１３円なら？", "2032-02-13は4円、2032-02-14〜2032-02-16は1日3円", 18, []int64{96, 93, 90, 87}},
		{"14円", "残り14円で試算しました。利用済み5円を加えた期間総額は19円", 19, []int64{96, 92, 89, 86}},
		{"期間総額14円", "利用済み5円を引いた残りは9円", 14, []int64{97, 95, 93, 91}},
		{"残額2円", "2032-02-13〜2032-02-14は1日1円、2032-02-15〜2032-02-16は1日0円", 7, []int64{99, 98, 98, 98}},
		{"残り予算0円", "2032-02-13〜2032-02-16は1日0円", 5, []int64{100, 100, 100, 100}},
		{"日額2円", "期間総額は13円", 13, []int64{98, 96, 94, 92}},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || len(r.Proposals) != 1 || !strings.Contains(r.Text, tc.explain) {
			t.Fatal(tc.q, e, r.Text)
		}
		p := r.Proposals[0]
		if *p.Input.Changes[0].Limit != tc.limit || len(p.Result.Proposed.Forecast.Days) != len(tc.expected) {
			t.Fatal(tc.q, r.Text)
		}
		for j, d := range p.Result.Proposed.Forecast.Days {
			if d.Closing != tc.expected[j] {
				t.Fatal(tc.q, d)
			}
		}
	}
}

func TestRemainingRolling(t *testing.T) {
	s := fixture()
	s.ForecastStart = "2032-02-16"
	s.BalanceSource = "試験"
	s.AsOf = s.ForecastStart + "T00:00:00+09:00"
	s.Facts = nil
	s.Budgets = s.Budgets[:1]
	u := &budgetUnit{id: "f", kind: dailyRate}
	r, _, err := s.reviseUnit(u, "残り12円")
	if err != nil || len(r.Proposals) != 1 || !strings.Contains(r.Text, "2032-02-16は12円です。") {
		t.Fatal(err, r.Text)
	}
	days := r.Proposals[0].Result.Proposed.Forecast.Days
	if len(days) != 1 || days[0].Closing != 88 {
		t.Fatal(days)
	}
}
