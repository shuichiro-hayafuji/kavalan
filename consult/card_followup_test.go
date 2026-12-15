package consult

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const followCard = `{"ReviseCard":{"Version":"v","Fee":0}}`
const cardNote = `{"Answer":"無関係な数字999円"}`

func TestCardRevisionHistory(t *testing.T) {
	s := fundingFixture()
	original := clone(s)
	var th Thread
	first, e := th.Discuss(t.Context(), s, 0, "相談", cardSteps(t, cardStepProposal, cardStepInput, cardNote))
	if e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "手数料を外してから額も調整", func(_ context.Context, turn Turn) (string, error) {
		var h historyItem
		if len(turn.Previous) != 1 || json.Unmarshal([]byte(turn.Previous[0]), &h) != nil || h.Card == nil || h.Card.Amount != 8 || h.Card.Fee != 2 || h.Card.Category != "日用品" || h.Card.Payment != "2032-02-16" || !h.Card.ExcludeEstimatedIncome {
			t.Fatal("missing context")
		}
		switch len(turn.History) {
		case 0:
			return followCard, nil
		case 1:
			return `{"Query":{"Kind":"budget_refs","Category":"日用品","Start":"2032-02-13","End":"2032-02-13"}}`, nil
		case 2:
			return `{"ReviseCard":{"Version":"v","Amount":6,"ExcludeEstimatedIncome":false}}`, nil
		}
		return cardNote, nil
	})
	if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(first.Proposals, r.Proposals) {
		t.Fatal(e, r.Text)
	}
	f := r.Funding[0]
	if !reflect.DeepEqual(f.Moves, []Deferral{{"home", "2032-02-16", 6, 0}}) || f.AvailableFrom != "2032-02-15" || f.ExcludeEstimatedIncome || f.Proposed.Total != 0 {
		t.Fatal(r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 2, "日付を調整", cardSteps(t, `{"ReviseCard":{"Version":"v","Payment":"2032-03-01","AvailableFrom":""}}`, cardNote))
	if e != nil || len(r.Funding) != 1 || r.Funding[0].AvailableFrom != "" || !reflect.DeepEqual(r.Funding[0].Moves, []Deferral{{"home", "2032-03-01", 6, 0}}) {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 3, "手数料は1円", nil)
	if e != nil || !r.LocalPreview || r.Funding[0].Moves[0].Payment != "2032-03-01" || !reflect.DeepEqual(s, original) {
		t.Fatal(e, r.Text)
	}
}

func TestCardRevisionBoundaries(t *testing.T) {
	s := fundingFixture()
	var th Thread
	if _, e := th.Discuss(t.Context(), s, 0, "相談", cardSteps(t, cardStepProposal, cardStepInput, cardNote)); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		raw string
		err error
	}{
		{`{"ReviseCard":{"Version":"old"}}`, ErrStale},
		{`{"ReviseCard":{"Version":"v","BudgetID":"other"}}`, ErrStep},
		{`{"ReviseCard":{"Version":"v","KeepFood":false}}`, ErrStep},
		{`{"ReviseCard":{"Version":"v","Fee":-1}}`, ErrChange},
		{`{"ReviseCard":{"Version":"v","Save":true}}`, ErrStep},
	} {
		if _, e := th.Discuss(t.Context(), s, 1, "修正", cardSteps(t, tc.raw)); !errors.Is(e, tc.err) {
			t.Fatal(tc.raw, e)
		}
	}
	var other Thread
	if _, e := other.Discuss(t.Context(), s, 0, "別の相談", cardSteps(t, followCard)); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
	if _, e := th.Discuss(t.Context(), s, 1, "別の話題", cardSteps(t, cardNote)); e != nil {
		t.Fatal(e)
	}
	if _, e := th.Discuss(t.Context(), s, 2, "前の試算", cardSteps(t, followCard)); !errors.Is(e, ErrStep) {
		t.Fatal(e)
	}
}

func TestCardRevisionAfterLocalPreview(t *testing.T) {
	s := fundingFixture()
	var th Thread
	for i, q := range []string{"案", "この案で日用品のうち8円を翌月のカード引落に回すと", "3月2日"} {
		if _, e := th.Discuss(t.Context(), s, uint64(i), q, homeProposal); e != nil {
			t.Fatal(e)
		}
	}
	r, e := th.Discuss(t.Context(), s, 3, "追加相談", cardSteps(t, `{"ReviseCard":{"Version":"v","Amount":100,"Fee":3}}`))
	if e != nil || len(r.Funding) != 0 || !strings.Contains(r.Text, "金額") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 4, "7円", nil)
	if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(r.Funding[0].Moves, []Deferral{{"home", "2032-03-02", 7, 3}}) {
		t.Fatal(e, r.Text)
	}
}
