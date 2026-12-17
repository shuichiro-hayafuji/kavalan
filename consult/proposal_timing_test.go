package consult

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestProposalIncomeTiming(t *testing.T) {
	s := fundingFixture()
	s.Facts = append(s.Facts, Fact{ID: "bonus", Category: "賞与", Date: "2032-03-01", Yen: yen(2), Confidence: "estimated"})
	b, err := NewBook(s)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	start, err := th.Discuss(t.Context(), s, 0, "変更", homeProposal)
	if err != nil {
		t.Fatal(err)
	}
	var last Reply
	for i, tc := range []struct {
		q             string
		n             int
		before, after int64
	}{
		{"この案で2月15日の給与を除くと副業はいくら必要？", 1, 13, 3},
		{"追加で3月1日の賞与が入らなかったら", 2, 15, 5},
		{"2月15日の給与を3月16日に延期", 2, 15, 5},
		{"3月1日の賞与を元に戻す", 1, 13, 3},
		{"この案で日用品のうち８円を２月１６日のカード引落に回すと、手数料2円", 1, 3, 5},
		{"2月15日の給与が2月17日に遅れたら", 1, 0, 2},
		{"入金の仮定を解除", 0, 0, 0},
		{"カード払いを解除", 0, 10, 0},
		{"この案で2月15日の給与が入らなかったら", 1, 13, 3},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(start.Proposals, r.Proposals) {
			t.Fatal(tc.q, e, r.Text)
		}
		f := r.Funding[0]
		if len(f.Delays) != tc.n || f.Current.Total != tc.before || f.Proposed.Total != tc.after {
			t.Fatal(tc.q, r.Text, f.Delays, f.Current.Total, f.Proposed.Total)
		}
		last = r
	}
	saved, e := b.Adopt(Choice{id, s.Version, "save", last.Revision, 1})
	if e != nil || !reflect.DeepEqual(saved.Current, start.Proposals[0].Result.Proposed) || !reflect.DeepEqual(s.Facts, b.Snapshot().Facts) {
		t.Fatal(e)
	}
}

func TestProposalTimingGuards(t *testing.T) {
	for _, q := range []string{"この案で2月15日の給与を除外", "この案で2月15日の給与を2月14日に延期", "この案で2月14日の給与が入らなかったら"} {
		s := fundingFixture()
		if strings.HasSuffix(q, "除外") {
			s.Facts = append(s.Facts, Fact{ID: "pay2", Category: "給与", Date: "2032-02-15", Yen: yen(8), Confidence: "estimated"})
		}
		var th Thread
		if _, e := th.Discuss(t.Context(), s, 0, "変更", homeProposal); e != nil {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, q, nil)
		if e != nil || len(r.Funding) != 0 || len(r.Proposals) != 1 || r.Text == "" {
			t.Fatal(e, r.Text)
		}
	}
}

func TestModelProposalTiming(t *testing.T) {
	s := fundingFixture()
	var th Thread
	run := func(rev uint64, actions ...string) Reply {
		t.Helper()
		r, e := th.Discuss(t.Context(), s, rev, "試算", func(_ context.Context, turn Turn) (string, error) {
			if len(turn.History) == len(actions) {
				return `{"Answer":"試算しました"}`, nil
			}
			return actions[len(turn.History)], nil
		})
		if e != nil || len(r.Funding) != 1 {
			t.Fatal(e, r.Text)
		}
		return r
	}
	preview := `{"Preview":{"Version":"v","Changes":[{"ID":"home","Limit":13}]}}`
	q := `{"Query":{"Kind":"estimated_income","Start":"2032-02-15","End":"2032-02-15","Category":"給与"}}`
	delay := `{"ProposalFunding":{"Version":"v","Delays":[{"FactID":"pay","Exclude":true}]}}`
	r := run(0, preview, q, delay)
	if r.Funding[0].Proposed.Total != 5 || r.Funding[0].Current.Total != 15 {
		t.Fatal(r.Text)
	}
	r = run(1, `{"ProposalFunding":{"Version":"v","Delays":[]}}`)
	if r.Funding[0].Proposed.Total != 0 || len(r.Funding[0].Delays) > 0 {
		t.Fatal(r.Text)
	}
	r = run(2, preview, q, `{"CardPreview":{"Version":"v","BudgetID":"home","Payment":"2032-02-16","Amount":8,"Fee":2,"Delays":[{"FactID":"pay","Exclude":true}]}}`)
	if r.Funding[0].Proposed.Total != 7 || r.Funding[0].Current.Total != 5 {
		t.Fatal(r.Text)
	}
	r = run(3, `{"ReviseCard":{"Version":"v","Fee":0}}`)
	if len(r.Funding[0].Delays) != 1 || r.Funding[0].Proposed.Total != 5 {
		t.Fatal(r.Text)
	}
	r = run(4, `{"ReviseCard":{"Version":"v","Delays":[]}}`)
	if len(r.Funding[0].Delays) != 0 || r.Funding[0].Proposed.Total != 0 {
		t.Fatal(r.Text)
	}
	for _, bad := range []string{`{"ProposalFunding":{"Version":"v","Delays":[{"FactID":"later","Exclude":true}]}}`, `{"ProposalFunding":{"Version":"v","Delays":[{"FactID":"pay","Date":"2032-02-14"}]}}`} {
		_, err := th.Discuss(t.Context(), s, 5, "試算", func(context.Context, Turn) (string, error) { return bad, nil })
		if !errors.Is(err, ErrChange) {
			t.Fatal(err)
		}
	}
}

func TestProposalIncomeAndTrial(t *testing.T) {
	s := fundingFixture()
	var th Thread
	_, err := th.Discuss(t.Context(), s, 0, "変更", homeProposal)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		q                       string
		held, distinct, exclude bool
		delays                  int
	}{
		{"2月16日に副業手取り6円", false, false, false, 0},
		{"2月15日の給与を2月16日に延期", true, false, false, 1},
		{"別の収入として再試算", false, true, false, 1},
		{"2月15日の給与を除外", false, false, false, 1},
		{"見込み入金を除くと", false, false, true, 0},
		{"見込み入金を含めて再計算", false, false, false, 0},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || len(r.Funding) != 1 {
			t.Fatal(tc.q, r.Text, e)
		}
		f := r.Funding[0]
		if (f.HeldTrial != nil) != tc.held || (f.TrialNet == nil) != tc.held || f.DistinctTrial != tc.distinct || f.ExcludeEstimatedIncome != tc.exclude || len(f.Delays) != tc.delays {
			t.Fatal(tc.q, r.Text)
		}
	}
}
