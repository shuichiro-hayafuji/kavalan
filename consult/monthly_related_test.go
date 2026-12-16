package consult

import (
	"errors"
	"reflect"
	"testing"
)

const mediaSeries = historyHeader + `card,A,a,2031-12-14,media,7
card,A,b,2032-01-14,media,7
`
const splitSeries = mediaSeries + `card,A,c,2031-12-15,media,19
card,A,d,2032-01-15,media,19
`

func TestMonthlySplitAfterRegistration(t *testing.T) {
	p, q := privateDir(t), privateDir(t)
	b := openTest(t, p, q)
	s := b.Snapshot()
	in := MonthlyInput{s.Version, mediaSeries}
	r, e := s.Monthly(in)
	if e != nil || len(r.Candidates) != 1 {
		t.Fatal(e)
	}
	old := r.Candidates[0]
	// 予定の費目と金額が明細から変更されていても、登録時のキーで照合する。
	review, e := b.ReviewMonthly(MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{{Key: old.Key, Choice: "continue", Category: "renamed", Amount: 8, First: old.First, PaymentDay: 15}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{review.ID, review.Version, "old"}); e != nil {
		t.Fatal(e)
	}
	b = openTest(t, p, q)
	s = b.Snapshot()
	in = MonthlyInput{s.Version, splitSeries}
	r, e = s.Monthly(in)
	if e != nil || len(r.Candidates) != 2 {
		t.Fatal(e, r)
	}
	for _, c := range r.Candidates {
		if c.Previous != "" || !reflect.DeepEqual(c.Related, []RelatedDecision{{0, "continue"}}) || len(c.Matches) != 1 {
			t.Fatal(c)
		}
		d := MonthlyChoice{Key: c.Key, Choice: "continue", Category: "new", Amount: c.History[0].Amount, First: c.First, PaymentDay: 15}
		req := MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{d}}
		if _, e = b.ReviewMonthly(req); !errors.Is(e, ErrSchedule) {
			t.Fatal("distinct required", e)
		}
		req.Choices[0].Distinct = true
		rev, e := b.ReviewMonthly(req)
		if e != nil {
			t.Fatal(e)
		}
		b.Discard(rev.ID)
	}
	if !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("changed stored decision")
	}
}

func TestMonthlyRelatedChoices(t *testing.T) {
	s := fixture()
	m := merchant{"card", "A", "media"}
	s.Schedule.Monthly = map[string]string{monthlyKey(m, 7): "once", monthlyKey(m, 19): "cancelled", monthlyKey(merchant{"wallet", "A", "media"}, 7): "continue", monthlyKey(merchant{"card", "B", "media"}, 7): "continue"}
	r, e := s.Monthly(MonthlyInput{s.Version, mediaSeries + "card,A,e,2032-02-10,media,19\n"})
	if e != nil || len(r.Candidates) != 1 {
		t.Fatal(e, r)
	}
	c := r.Candidates[0]
	if c.Previous != "" || !reflect.DeepEqual(c.Related, []RelatedDecision{{7, "once"}, {19, "cancelled"}}) || len(c.Matches) != 0 {
		t.Fatal(c)
	}
	s.Schedule.Monthly[monthlyKey(m, 0)] = "cancelled"
	r, e = s.Monthly(MonthlyInput{s.Version, splitSeries + "card,A,e,2032-01-14,media,7\n"})
	if e != nil || len(r.NeedsReview) != 1 || r.NeedsReview[0].Previous != "once" || !reflect.DeepEqual(r.NeedsReview[0].Related, []RelatedDecision{{0, "cancelled"}}) {
		t.Fatal(e, r)
	}
	for _, other := range []merchant{{"card", "C", "media"}, {"bank", "A", "media"}, {"card", "A", "other"}} {
		v, _ := s.relatedMonthly(other, 0, c.History)
		if len(v) != 0 {
			t.Fatal(other, v)
		}
	}
}
