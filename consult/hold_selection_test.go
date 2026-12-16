package consult

import (
	"reflect"
	"testing"
)

func TestHoldSelection(t *testing.T) {
	s := fixture()
	s.Opening = 180
	s.Budgets[0].Category = "食費"
	s.Budgets[1].Category = "交際費"
	s.Budgets[1].Start = "2032-02-15"
	s.Budgets[1].End = s.End
	s.Budgets[1].Spent = 3
	s.Budgets[2].Category = "交通費"
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	var rev uint64
	ask := func(q string) Reply {
		r, e := th.Discuss(t.Context(), s, rev, q, nil)
		if e != nil {
			t.Fatal(q, e)
		}
		rev++
		return r
	}
	check := func(r Reply, travel, social int64) {
		t.Helper()
		if len(r.Proposals) != 1 {
			t.Fatal(r.Text, r.DraftChoices)
		}
		c := r.Proposals[0].Result
		d := c.Differences
		if len(d) != 2 || d[0].ID != "u" || d[0].After != travel || d[0].Hold == nil || d[0].Hold.Remaining != travel-12 || d[1].ID != "s" || d[1].After != social || c.Proposed.Forecast.Days[3].Closing != 105-travel-social {
			t.Fatal(d, c.Proposed.Forecast.Days[3])
		}
	}
	ask("未配分の交通費を確保")
	ask("残額30円")
	ask("この案で交際費の上限は？")
	check(ask("この上限で試算して"), 42, 63)
	r := ask("２０円なら？")
	if len(r.Proposals) != 0 || !reflect.DeepEqual(r.DraftChoices, []string{"2032-02-15からの交通費を20円", "2032-02-15からの交際費を20円"}) {
		t.Fatal(r.Text, r.DraftChoices)
	}
	r = ask(r.DraftChoices[1])
	if len(r.Proposals) != 0 || len(r.DraftChoices) != 2 {
		t.Fatal(r.Text, r.DraftChoices)
	}
	check(ask(r.DraftChoices[1]), 42, 23)
	check(ask("交際費だけを総額30円"), 42, 30)
	if r = ask("交際費を2円"); len(r.DraftChoices) != 2 {
		t.Fatal(r)
	}
	if r = ask("総額2円"); len(r.Proposals) != 0 {
		t.Fatal(r)
	}
	check(ask("残り27円"), 42, 30)
	r = ask("残額28円")
	if len(r.DraftChoices) != 2 {
		t.Fatal(r.Text)
	}
	check(ask(r.DraftChoices[0]), 40, 30)
	if b.Snapshot().Budgets[2].Limit != 50 {
		t.Fatal("採用前の変更")
	}
	_, e = b.Adopt(Choice{id, s.Version, "apply", rev, 1})
	if e != nil {
		t.Fatal(e)
	}
	now := b.Snapshot()
	if now.Budgets[0] != s.Budgets[0] || now.Budgets[1].Limit != 30 || now.Budgets[1].Spent != 3 || now.Budgets[2].Limit != 40 || now.Budgets[2].Mode != "hold" || !reflect.DeepEqual(s.Facts, now.Facts) {
		t.Fatal(now.Budgets)
	}
}

func TestHoldSelectionPeriods(t *testing.T) {
	s := fixture()
	s.Budgets[1].Category = "交通費"
	s.Budgets[2].Category = "交通費"
	d, e := s.holdDifference(s.Budgets[2], HoldPreview{})
	if e != nil {
		t.Fatal(e)
	}
	rows := append([]Difference{d}, s.differences([]Change{{ID: "s", Limit: yen(19)}})...)
	wait := &holdSelection{rows: rows}
	r, ok, e := s.followHoldAmount("交通費の総額を18円", nil, wait, nil)
	if !ok || e != nil || len(r.Proposals) != 0 || !reflect.DeepEqual(r.DraftChoices, []string{"2032-02-15からの交通費を総額18円", "2032-02-13からの交通費を総額18円"}) {
		t.Fatal(r.Text, r.DraftChoices, e)
	}
	for i, q := range r.DraftChoices {
		out, ok, e := s.followHoldAmount(q, nil, r.holdWait, nil)
		if e != nil || !ok || len(out.Proposals) != 1 {
			t.Fatal(q, out.Text, e)
		}
		got := out.Proposals[0].Result.Differences
		if got[i].After != 18 || !reflect.DeepEqual(got[1-i], rows[1-i]) || rows[0].Hold.Remaining != 38 {
			t.Fatal(got)
		}
	}
}
