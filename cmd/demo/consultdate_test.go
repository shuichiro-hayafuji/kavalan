package main

import (
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
)

func yearEndBook() consult.Snapshot {
	salary, bill := int64(800), int64(-1200)
	return consult.Snapshot{
		Version: "test", Start: "2034-12-15", End: "2035-02-14", Anchor: 15, Opening: 1600,
		AsOf: "2034-12-15T00:00:00+09:00", BalanceSource: "架空の残高",
		Facts: []consult.Fact{
			{ID: "salary", Category: "給与", Date: "2034-12-30", Yen: &salary, Confidence: "estimated"},
			{ID: "bill", Category: "固定費", Date: "2034-12-31", Yen: &bill, Confidence: "confirmed"},
		},
		Budgets: []consult.Budget{
			{ID: "home", Category: "日用品", Start: "2034-12-15", End: "2035-01-14", Mode: "dated", Payment: "2034-12-15", Limit: 600},
			{ID: "food", Category: "食費", Start: "2034-12-15", End: "2035-01-14", Mode: "daily", Limit: 310},
			{ID: "social", Category: "交際費", Start: "2035-01-15", End: "2035-02-14", Mode: "dated", Payment: "2035-01-15", Limit: 100},
		},
	}
}

func TestConsultationYearEnd(t *testing.T) {
	s := yearEndBook()
	ask := func(q string) consult.Reply {
		t.Helper()
		r, e := s.Discuss(t.Context(), q, simulate)
		if e != nil {
			t.Fatal(q, e)
		}
		return r
	}
	for _, q := range []string{"12月30日の給与が1月3日に遅れたら副業はいくら必要？", "２０３４年１２月３０日の給与が２０３５年１月３日に遅れたら副業はいくら必要？", "2034-12-30の給与が1/3に遅れたら副業はいくら必要？"} {
		r := ask(q)
		if len(r.Funding) != 1 {
			t.Fatal(q, r.Text)
		}
		f := r.Funding[0]
		if len(f.Delays) != 1 || f.Delays[0].Original != "2034-12-30" || f.Delays[0].Date != "2035-01-03" || f.Current.Total != 0 || f.Proposed.Total != 390 || len(f.Proposed.Deadlines) != 3 || f.Proposed.Deadlines[0] != (consult.Deadline{Date: "2034-12-31", Additional: 370, Cumulative: 370}) || f.Proposed.Deadlines[2].Date != "2035-01-02" {
			t.Fatal(q, f.Proposed.Deadlines)
		}
	}
	r := ask("日用品の500円を1月10日払いにしたら副業は？")
	if len(r.Funding) != 1 || len(r.Funding[0].Moves) != 1 || r.Funding[0].Moves[0].Payment != "2035-01-10" {
		t.Fatal(r.Text)
	}
	r = ask("2034-12-28に食費で20円買う。カード引落は1月10日")
	if len(r.Advice) != 1 || r.Advice[0].Payment != "2035-01-10" || r.Sources[0].Scope != "食費 ・ 2034-12-28" {
		t.Fatal(r.Text)
	}
	r = ask("12月30日から1月2日までの入出金の照合結果は？")
	if len(r.Sources) != 1 || !strings.Contains(r.Text, "照会した2件") {
		t.Fatal(r.Text)
	}
	r = ask("1月15日からの交際費は副業なしでいくら使える？")
	if len(r.Rooms) != 1 || r.Sources[0].Scope != "交際費 ・ 2035-01-15" {
		t.Fatal(r.Text)
	}
	var thread consult.Thread
	for i, q := range []string{"１月１５日からの交際費を２００円に", "２５０円なら？"} {
		r, e := thread.Discuss(t.Context(), s, uint64(i), q, simulate)
		if e != nil || len(r.Proposals) != 1 {
			t.Fatal(q, r.Text, e)
		}
		d := r.Proposals[0].Result.Differences
		if len(d) != 1 || d[0].ID != "social" || d[0].Start != "2035-01-15" || d[0].After != int64(200+50*i) {
			t.Fatal(q, d)
		}
	}
	for _, q := range []string{"12月30日の給与が12月29日に遅れたら副業はいくら必要？", "2034年1月15日の交際費を200円に", "来年1月15日からの交際費を200円に", "日用品の500円を2月15日払いにしたら副業は？", "12月31日から1月32日までの給与を照合", "1月15日に交際費で20円買う。カード引落は12月20日", "2月29日からの交際費は副業なしでいくら使える？"} {
		r := ask(q)
		if len(r.Sources)+len(r.Proposals)+len(r.Advice)+len(r.Rooms)+len(r.Funding) != 0 || r.Text == "" {
			t.Error(q, r.Text)
		}
	}
}
