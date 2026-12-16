package consult

import (
	"reflect"
	"testing"
)

func TestHoldAmount(t *testing.T) {
	s := heldSample()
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
	ask("確保済みの交通費を2032-02-16に一括")
	ask("この案で見込み入金を除くと副業はいくら必要？")
	r := ask("２０円なら？")
	if len(r.Proposals) != 0 || !reflect.DeepEqual(r.DraftChoices, []string{"総額20円", "残額20円"}) {
		t.Fatal(r.Text, r.DraftChoices)
	}
	if r = ask("総額6円"); len(r.Proposals) != 0 {
		t.Fatal(r.Text)
	}
	if r = ask("総額20円"); len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].Hold.Remaining != 13 {
		t.Fatal(r.Text)
	}
	r = ask("残額20円")
	if len(r.Proposals) != 1 || len(r.Funding) != 1 || !r.Funding[0].ExcludeEstimatedIncome {
		t.Fatal(r.Text)
	}
	c := r.Proposals[0].Result
	d := c.Differences[0]
	if d.After != 27 || d.Delta != 2 || d.Hold.Remaining != 20 || d.Hold.Payment != s.End || c.Proposed.Forecast.Days[3].Closing != 3 || c.Impact.WithoutIncome.Proposed.Total != 17 {
		t.Fatal(d, c.Impact)
	}
	a, e := b.Adopt(Choice{id, s.Version, "apply", rev, 1})
	if e != nil || !reflect.DeepEqual(a.Current, c.Proposed) {
		t.Fatal(e, a)
	}
	now := b.Snapshot()
	if now.Budgets[0].Limit != 27 || now.Budgets[0].Spent != 7 || now.Budgets[0].Payment != s.End || !reflect.DeepEqual(s.Facts, now.Facts) || !reflect.DeepEqual(s.Purchases, now.Purchases) {
		t.Fatal(now)
	}
}

func TestHoldAmountScope(t *testing.T) {
	s := heldSample()
	s.Purchases = nil
	s.Budgets[0].Spent = 0
	th := new(Thread)
	_, e := th.Discuss(t.Context(), s, 0, "確保済みの交通費を日割り", nil)
	if e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "30", nil)
	if e != nil || len(r.Proposals) != 1 {
		t.Fatal(r.Text, e)
	}
	c := r.Proposals[0].Result
	if c.Proposed.Forecast.Days[0].Closing != 0 || c.Differences[0].After != 30 {
		t.Fatal(c)
	}
	c.Differences[0].Hold.Remaining++
	if _, e = s.prepareProposal(c.Differences); e == nil {
		t.Fatal("残額の不一致")
	}
}
