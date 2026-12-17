package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestExistingHold(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{ID: "extra", Category: "臨時収入", Date: "2032-02-15", Yen: yen(20), Confidence: "estimated"})
	s.Budgets = append(s.Budgets, Budget{"other", "未配分の別費目", "2032-02-13", "2032-02-14", 8, 0, "unknown", ""})
	backup := privateDir(t)
	b, e := OpenLocalBook(privateDir(t), backup, s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	old := b.Snapshot()
	menu, e := th.Discuss(t.Context(), old, 0, "未配分の予算を確認", nil)
	if e != nil || len(menu.DraftChoices) != 2 || len(menu.Proposals) != 0 {
		t.Fatal(e, menu)
	}
	r, e := th.Discuss(t.Context(), old, 1, menu.DraftChoices[0], nil)
	if e != nil || len(r.Proposals) != 1 || !strings.Contains(r.Text, "残り38円") {
		t.Fatal(e, r)
	}
	c := r.Proposals[0].Result
	d := c.Differences[0]
	if d.Before != 50 || d.After != 50 || d.Delta != 0 || d.Hold == nil || *d.Hold != (BudgetHold{Date: "2032-02-15", Remaining: 38}) || len(c.Current.Undated) != 2 || len(c.Proposed.Undated) != 1 || c.Proposed.Undated["other"] != 8 || c.Impact.Current.Total != 0 || c.Impact.Proposed.Total != 33 || c.Impact.Proposed.FirstDeadline != "2032-02-15" || c.Impact.WithoutIncome.Current.Total != 15 || c.Impact.WithoutIncome.Proposed.Total != 53 {
		t.Fatal(d, c.Impact, c.Current.Undated, c.Proposed.Undated)
	}
	follow, e := th.Discuss(t.Context(), old, 2, "この案で見込み入金を除くと副業はいくら必要？", nil)
	if e != nil || len(follow.Funding) != 1 || follow.Funding[0].Current.Total != 15 || follow.Funding[0].Proposed.Total != 53 || !reflect.DeepEqual(b.Snapshot(), old) {
		t.Fatal(e, follow)
	}
	for _, entry := range modelHistory(th.previous) {
		if strings.Contains(entry, "misc") || strings.Contains(entry, "別費目") {
			t.Fatal(entry)
		}
	}
	choice := Choice{id, s.Version, "save", 3, 1}
	a, e := b.Adopt(choice)
	if e != nil || !reflect.DeepEqual(a.Current, c.Proposed) {
		t.Fatal(e, a.Current, c.Proposed)
	}
	recovered := openTest(t, privateDir(t), backup)
	again, e := recovered.Adopt(choice)
	if e != nil || !reflect.DeepEqual(a, again) {
		t.Fatal(e)
	}
	now := recovered.Snapshot()
	old.Budgets[2].Mode = "hold"
	if !reflect.DeepEqual(old.Budgets, now.Budgets) || !reflect.DeepEqual(now.Facts, old.Facts) {
		t.Fatal(now)
	}
}

func TestExistingHoldRecheck(t *testing.T) {
	s := fixture()
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	r, e := th.Discuss(t.Context(), s, 0, "未配分のmiscを確保して", nil)
	if e != nil || len(r.Proposals) != 1 {
		t.Fatal(e, r)
	}
	changeIncome(t, b)
	c := Choice{id, s.Version, "first", 1, 1}
	if _, e = b.Adopt(c); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	next, e := b.recheck(c)
	if e != nil || len(next.Reply.Proposals) != 1 || next.Reply.Proposals[0].Result.Impact.Proposed.Total != 0 || b.Snapshot().Budgets[2].Mode != "unknown" {
		t.Fatal(e, next)
	}
	_, e = b.Adopt(Choice{next.ThreadID, next.Reply.Version, "second", 1, 1})
	if e != nil || b.Snapshot().Budgets[2].Mode != "hold" {
		t.Fatal(e)
	}
}

func TestExistingHoldScope(t *testing.T) {
	s := fixture()
	const op = `{"HoldPreview":{"Version":"v1","Category":"misc","Start":"2032-02-15"}}`
	r, e := s.Discuss(t.Context(), "残りを取り分けたい", cardSteps(t, op))
	if e != nil || len(r.Proposals) != 1 || !r.LocalPreview {
		t.Fatal(e, r)
	}
	diffs := r.Proposals[0].Result.Differences
	diffs[0].Hold.Remaining++
	if _, e = s.prepareProposal(diffs); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	if _, e = parseStep(`{"HoldPreview":{"Version":"v1","Remaining":1}}`); e == nil {
		t.Fatal("上書き")
	}
	if _, e = s.previewHold(HoldPreview{Version: "old", Category: "misc"}); !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	s.Budgets = append(s.Budgets, Budget{"second", "misc", "2032-02-15", s.End, 2, 0, "unknown", ""})
	r, e = s.Discuss(t.Context(), "未配分のmiscを確保", nil)
	if e != nil || len(r.Proposals)+len(r.DraftChoices) != 0 || !strings.Contains(r.Text, "複数") {
		t.Fatal(e, r)
	}
	s.Budgets[3].Spent = 2
	s.Budgets[2].Spent = 51
	r, e = s.Discuss(t.Context(), "未配分の予算を確認", nil)
	if e != nil || len(r.Proposals)+len(r.DraftChoices) != 0 || !strings.Contains(r.Text, "ありません") {
		t.Fatal(e, r)
	}
}

func TestExistingHoldWithLimit(t *testing.T) {
	s := fixture()
	s.Opening = 180
	s.Budgets[1].Category = "交際費"
	s.Budgets[1].Start = "2032-02-15"
	s.Budgets[1].End = s.End
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	for i, question := range []string{"未配分のmiscを確保", "この案で交際費の上限は？", "この上限で試算して"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), question, nil)
		if e != nil {
			t.Fatal(i, e)
		}
		if i == 1 && (len(r.Rooms) != 1 || r.Rooms[0].Maximum != 52) {
			t.Fatal(r.Text, r.Rooms)
		}
		if i == 2 {
			if len(r.Proposals) != 1 {
				t.Fatal(r.Text)
			}
			c := r.Proposals[0].Result
			if len(c.Differences) != 2 || c.Differences[0].Hold == nil || c.Proposed.Forecast.Days[3].Closing != 0 || c.Current.Forecast.Days[3].Closing != 65 {
				t.Fatal(c)
			}
		}
	}
	if _, e = b.Adopt(Choice{id, s.Version, "pair", 3, 1}); e != nil {
		t.Fatal(e)
	}
	snap := b.Snapshot()
	if snap.Budgets[2].Mode != "hold" || snap.Budgets[1].Limit != 52 {
		t.Fatal(snap.Budgets)
	}
}
