package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const cardStepProposal = `{"Preview":{"Version":"v","Changes":[{"ID":"home","Limit":13}]}}`
const cardStepInput = `{"CardPreview":{"Version":"v","BudgetID":"home","Amount":8,"Payment":"2032-02-16","Fee":2,"AvailableFrom":"2032-02-15","ExcludeEstimatedIncome":true}}`

func cardSteps(t *testing.T, steps ...string) Next {
	return func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) >= len(steps) {
			t.Fatal("unexpected step")
		}
		return steps[len(turn.History)], nil
	}
}

func TestCardStepHistory(t *testing.T) {
	s := fundingFixture()
	old := clone(s)
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "両方試す", func(_ context.Context, turn Turn) (string, error) {
		n := len(turn.History)
		switch n {
		case 0:
			return cardStepProposal, nil
		case 1:
			return cardStepInput, nil
		case 2, 4:
			var f FundingResult
			if err := json.Unmarshal([]byte(turn.History[n-1].Result), &f); err != nil || len(f.Moves) != 1 || f.Current.Total != 5 || f.Proposed.Total != int64(5+n) {
				t.Fatal(n, err, f.Current.Total, f.Proposed.Total)
			}
			if n == 2 {
				return `{"Query":{"Kind":"budget_refs","Category":"日用品","Start":"2032-02-13","End":"2032-02-13"}}`, nil
			}
			return `{"Answer":"補足"}`, nil
		}
		return strings.Replace(cardStepInput, `"Fee":2`, `"Fee":4`, 1), nil
	})
	if e != nil || len(r.Proposals) != 1 || len(r.Funding) != 1 || r.Funding[0].Moves[0].Fee != 4 || !strings.Contains(r.Text, "補足") || !strings.Contains(r.Text, "引落は登録されません") || len(r.Sources) != 4 {
		t.Fatal(e, r.Text, r.Sources)
	}
	r, e = th.Discuss(t.Context(), s, 1, "手数料なし", nil)
	if e != nil || len(r.Funding) != 1 || r.Funding[0].Proposed.Total != 5 || r.Funding[0].AvailableFrom != "2032-02-15" || !r.Funding[0].ExcludeEstimatedIncome || !reflect.DeepEqual(s, old) {
		t.Fatal(e, r.Text)
	}
}
func TestCardStepLimits(t *testing.T) {
	s := fundingFixture()
	for _, tc := range []struct {
		steps []string
		err   error
	}{
		{[]string{cardStepInput}, ErrStep},
		{[]string{cardStepProposal, cardStepProposal, cardStepInput}, ErrStep},
		{[]string{cardStepProposal, cardStepInput, cardStepProposal}, ErrStep},
		{[]string{cardStepProposal, strings.Replace(cardStepInput, `"v"`, `"old"`, 1)}, ErrStale},
		{[]string{cardStepProposal, strings.Replace(cardStepInput, "home", "other", 1)}, ErrChange},
		{[]string{cardStepProposal, strings.Replace(cardStepInput, `"Fee":2`, `"Fee":-1`, 1)}, ErrChange},
		{[]string{cardStepProposal, strings.Replace(cardStepInput, `"Fee":2`, `"Save":true`, 1)}, ErrStep},
		{[]string{cardStepProposal, strings.Replace(cardStepInput, `"Fee":2`, `"Proposed":{}`, 1)}, ErrStep},
	} {
		if _, e := s.Discuss(t.Context(), "確認", cardSteps(t, tc.steps...)); !errors.Is(e, tc.err) {
			t.Fatal(tc.steps, e)
		}
	}
}
func TestCardStepRequestMissing(t *testing.T) {
	s := fundingFixture()
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "試算", cardSteps(t, cardStepProposal, strings.Replace(cardStepInput, "2032-02-16", "", 1)))
	if e != nil || len(r.Funding) != 0 || !strings.Contains(r.Text, "引落日") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 1, "2月16日", nil)
	if e != nil || len(r.Funding) != 1 || r.Funding[0].Moves[0].Amount != 8 || r.Funding[0].AvailableFrom != "2032-02-15" {
		t.Fatal(e, r.Text)
	}
}

func TestCardStepAdoptionOnlyChangesLimit(t *testing.T) {
	b, e := NewBook(fundingFixture())
	if e != nil {
		t.Fatal(e)
	}
	id, _ := b.StartThread()
	th, _ := b.thread(id)
	s := b.Snapshot()
	r, e := th.Discuss(t.Context(), s, 0, "組み合わせる", cardSteps(t, cardStepProposal, cardStepInput, `{"Answer":"比較しました"}`))
	if e != nil || len(r.Funding) != 1 || r.Funding[0].Proposed.Total != 7 || !reflect.DeepEqual(s, b.Snapshot()) {
		t.Fatal(e, r.Text)
	}
	a, e := b.Adopt(Choice{id, s.Version, "card-preview", r.Revision, 1})
	if e != nil || !reflect.DeepEqual(a.Current, r.Proposals[0].Result.Proposed) || a.Coverage.Total != 0 {
		t.Fatal(e, a.Coverage)
	}
	after := b.Snapshot()
	if after.Budgets[0].Limit != 13 || after.Budgets[0].Spent != 3 || !reflect.DeepEqual(after.Facts, s.Facts) {
		t.Fatal("trial persisted")
	}
}
