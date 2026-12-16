package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestTrialOnBudgetAndShift(t *testing.T) {
	s := fundingFixture()
	s.Opening = 0
	old := clone(s)
	var th Thread
	first, err := th.Discuss(t.Context(), s, 0, "変更", homeProposal)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		question                  string
		before, after, early, net int64
		held                      bool
	}{
		{"この案で2月15日に副業手取り4円", 20, 10, 10, 4, false},
		{"日用品8円を2月16日のカード引落に回すと、手数料2円", 10, 7, 2, 4, false},
		{"副業の手取りは6円", 10, 11, 2, 6, true},
		{"別の収入として再試算", 10, 5, 2, 6, false},
		{"見込み入金を除くと", 10, 11, 2, 6, false},
		{"見込み入金を含めると", 10, 11, 2, 6, true},
		{"副業の最短入金日は3月16日", 10, 11, 11, 6, false},
		{"仮の副業入金を解除", 10, 11, 11, 0, false},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.question, nil)
		if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(first.Proposals, r.Proposals) {
			t.Fatal(i, e, r.Text)
		}
		f := r.Funding[0]
		n := f.TrialNet
		if tc.held {
			n = f.HeldTrial
		}
		if (f.HeldTrial != nil) != tc.held || f.DistinctTrial != (i == 3) || (tc.net > 0 && (n == nil || *n != tc.net)) || (tc.net == 0 && n != nil) || f.Current.Total != tc.before || f.Proposed.Total != tc.after || f.Proposed.BeforeAvailable != tc.early {
			t.Fatal(i, r.Text, f.Current.Total, f.Proposed.Total, f.Proposed.BeforeAvailable)
		}
	}
	if !reflect.DeepEqual(old, s) {
		t.Fatal("mutated")
	}
}

func TestCardTrialStep(t *testing.T) {
	s := fundingFixture()
	var th Thread
	q := strings.Replace(cardStepInput, `"Fee":2`, `"Fee":2,"TrialNet":3`, 1)
	r, e := th.Discuss(t.Context(), s, 0, "比較", cardSteps(t, cardStepProposal, q, `{"Answer":"確認"}`))
	if e != nil || r.Funding[0].Current.Total != 2 || r.Funding[0].Proposed.Total != 4 {
		t.Fatal(e, r.Text)
	}
	for i, step := range []string{`{"ReviseCard":{"Version":"v","Fee":1}}`, `{"ReviseCard":{"Version":"v","TrialNet":0}}`} {
		r, e = th.Discuss(t.Context(), s, uint64(i+1), "条件調整", cardSteps(t, step, `{"Answer":"再計算"}`))
		if e != nil || r.Funding[0].Proposed.Total != int64(3+i*3) {
			t.Fatal(e, r.Text)
		}
	}
	for _, bad := range []string{`"TrialNet":-1`, `"TrialNet":1000000000`, `"DistinctTrial":true`} {
		var rejected Thread
		if _, e := rejected.Discuss(t.Context(), s, 0, "比較", cardSteps(t, cardStepProposal, strings.Replace(q, `"TrialNet":3`, bad, 1), `{"Answer":"確認"}`)); e == nil {
			t.Fatal(bad)
		}
	}
}
