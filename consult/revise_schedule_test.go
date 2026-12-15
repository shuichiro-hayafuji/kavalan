package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestReviseScheduledBudget(t *testing.T) {
	s := heldSample()
	s.End = "2032-04-14"
	s.Opening = 20
	s.Facts[0].Date = "2032-03-15"
	s.Facts[0].Yen = yen(35)
	s.Budgets[0].End = "2032-02-14"
	s.Budgets[0].Mode, s.Budgets[0].Payment = "dated", "2032-02-18"
	s.Budgets = append(s.Budgets, Budget{"next", "交通費", "2032-02-15", "2032-03-14", 5, 0, "dated", "2032-02-15"})
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	old := b.Snapshot()
	ask := func(i uint64, q string) Reply {
		r, e := th.Discuss(t.Context(), old, i, q, nil)
		if e != nil {
			t.Fatal(i, e)
		}
		return r
	}
	initial := ask(0, "日割り・一括の予算を変更")
	if !reflect.DeepEqual(initial.DraftChoices, []string{"交通費の予算配分を変更"}) {
		t.Fatal(initial)
	}
	periods := ask(1, initial.DraftChoices[0])
	if len(periods.DraftChoices) != 2 || len(periods.Proposals) != 0 {
		t.Fatal(periods)
	}
	options := ask(2, periods.DraftChoices[0])
	if len(options.DraftChoices) != 4 || !strings.Contains(options.Text, "2032-02-18") {
		t.Fatal(options)
	}
	prompt := ask(3, options.DraftChoices[1])
	if len(prompt.Proposals) != 0 || prompt.holdDate == nil {
		t.Fatal(prompt)
	}
	r := ask(4, "3月16日")
	if len(r.Proposals) != 1 || !reflect.DeepEqual(b.Snapshot(), old) {
		t.Fatal(r.Text)
	}
	c := r.Proposals[0].Result
	h := c.Differences[0].Hold
	if h.PreviousMode != "dated" || h.PreviousPayment != "2032-02-18" || h.Payment != "2032-03-16" || h.Remaining != 18 || c.Impact.Current.Total != 10 || c.Impact.Current.FirstDeadline != "2032-02-18" || c.Impact.Proposed.Total != 0 || len(c.Impact.Payments) != 1 || c.Impact.Payments[0].Date != h.Payment {
		t.Fatal(h, c.Impact)
	}
	for i, d := range c.Required.Days {
		required, planned := int64(20), int64(20)
		if d.Date >= "2032-02-15" {
			planned -= 5
		}
		if d.Date >= "2032-02-16" {
			required -= 7
			planned -= 7
		}
		if d.Date >= "2032-03-15" {
			required += 35
			planned += 35
		}
		if d.Date >= "2032-03-16" {
			planned -= 18
		}
		if d.Closing != required || c.Proposed.Forecast.Days[i].Closing != planned {
			t.Fatal(d, c.Proposed.Forecast.Days[i])
		}
	}
	f := ask(5, "この案で見込み入金を除くと副業はいくら必要？")
	if len(f.Funding) != 1 || f.Funding[0].Current.Total != 10 || f.Funding[0].Proposed.Total != 10 || f.Funding[0].Proposed.Deadlines[0].Date != "2032-03-16" {
		t.Fatal(f)
	}
	saved, e := b.Adopt(Choice{id, s.Version, "date", 6, 1})
	if e != nil || !reflect.DeepEqual(saved.Current, c.Proposed) {
		t.Fatal(e)
	}
	now := b.Snapshot()
	old.Budgets[0].Payment = h.Payment
	if !reflect.DeepEqual(now.Budgets, old.Budgets) || !reflect.DeepEqual(now.Facts, old.Facts) || !reflect.DeepEqual(now.Purchases, old.Purchases) {
		t.Fatal(now)
	}
}

func TestReviseScheduledScope(t *testing.T) {
	s := heldSample()
	s.Budgets[0].Mode = "daily"
	r, e := s.Discuss(t.Context(), "交通費の予算を日割り", nil)
	if e != nil || len(r.Proposals) != 0 || !strings.Contains(r.Text, "同じ") {
		t.Fatal(e, r)
	}
	for _, tc := range []struct {
		action, mode string
		first        int64
	}{{"まとめて確保", "hold", -8}, {"未配分に戻す", "unknown", 10}, {"2月16日に一括", "dated", 10}} {
		r, e := s.Discuss(t.Context(), "2032-02-13からの交通費の予算を"+tc.action, nil)
		if e != nil || len(r.Proposals) != 1 {
			t.Fatal(e, r)
		}
		c := r.Proposals[0].Result
		if c.Differences[0].Hold.Mode != tc.mode || c.Proposed.Forecast.Days[0].Closing != tc.first || c.Current.Forecast.Days[0].Closing != 4 {
			t.Fatal(tc, c)
		}
		c.Differences[0].Hold.PreviousMode = "dated"
		if _, e = s.prepareProposal(c.Differences); !errors.Is(e, ErrStale) {
			t.Fatal(e)
		}
	}
	r, e = s.Discuss(t.Context(), "日を変えたい", cardSteps(t, `{"HoldPreview":{"Version":"v","Scheduled":true,"Mode":"dated","Category":"交通費","Payment":"2032-02-15"}}`))
	if e != nil || len(r.Proposals) != 1 || r.Proposals[0].Result.Differences[0].Hold.Payment != "2032-02-15" {
		t.Fatal(e, r)
	}
	s.Budgets = append(s.Budgets, Budget{"dup", "交通費", s.Start, s.End, 9, 0, "dated", s.Start})
	r, e = s.Discuss(t.Context(), "交通費の予算をまとめて確保", nil)
	if e != nil || len(r.Proposals)+len(r.DraftChoices) != 0 || !strings.Contains(r.Text, "複数") {
		t.Fatal(e, r)
	}
}
