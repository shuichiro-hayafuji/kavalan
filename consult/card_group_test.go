package consult

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func groupFixture() Snapshot {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"social", "交際費", "2032-02-13", "2032-02-14", 15, 0, "dated", "2032-02-13"})
	return s
}

const groupStep = `{"CardPreview":{"Version":"v","BudgetID":"home","Amount":8,"Payment":"2032-02-16","Fee":2,"Additional":[{"BudgetID":"social","Amount":6,"Payment":"2032-02-17","Fee":1}]}}`

func TestGroupCardModel(t *testing.T) {
	var th Thread
	s := groupFixture()
	old := clone(s)
	r, e := th.Discuss(t.Context(), s, 0, "二つの費目", cardSteps(t, cardStepProposal, groupStep, cardNote))
	if e != nil || len(r.Funding) != 1 || len(r.Funding[0].Moves) != 2 || r.Funding[0].MoveCategories["social"] != "交際費" {
		t.Fatal(e, r.Text)
	}
	for _, step := range []string{`{"ReviseCard":{"Version":"v","Fee":0}}`, `{"ReviseCard":{"Version":"v","BudgetID":"other","Fee":0}}`} {
		if _, e := th.Discuss(t.Context(), s, 1, "修正", cardSteps(t, step)); !errors.Is(e, ErrChange) && !errors.Is(e, ErrStep) {
			t.Fatal(e)
		}
	}
	r, e = th.Discuss(t.Context(), s, 1, "交際費の条件を見直す", cardSteps(t, `{"ReviseCard":{"Version":"v","BudgetID":"social","Fee":0,"Amount":5}}`, `{"ReviseCard":{"Version":"v","BudgetID":"home","Payment":"2032-02-18"}}`, cardNote))
	want := []Deferral{{"home", "2032-02-18", 8, 2}, {"social", "2032-02-17", 5, 0}}
	if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(r.Funding[0].Moves, want) || !reflect.DeepEqual(old, s) {
		t.Fatal(e, r.Text, r.Funding)
	}
	for _, bad := range []string{strings.Replace(groupStep, "social", "home", 1), strings.Replace(groupStep, "social", "unknown", 1), strings.Replace(groupStep, `"Fee":1`, `"Fee":-1`, 1)} {
		var other Thread
		if _, e := other.Discuss(t.Context(), s, 0, "重複など", cardSteps(t, cardStepProposal, bad, cardNote)); !errors.Is(e, ErrChange) {
			t.Fatal(e)
		}
	}
}

func TestGroupCardLocal(t *testing.T) {
	var th Thread
	s := groupFixture()
	_, e := th.Discuss(t.Context(), s, 0, "相談", cardSteps(t, cardStepProposal, cardNote))
	if e != nil {
		t.Fatal(e)
	}
	for i, q := range []string{"この案で日用品のうち8円を2月16日のカード引落に回すと、手数料2円、交際費のうち6円を2月17日のカード引落に回すと、手数料1円", "5円", "手数料なし", "2月19日", "交際費の手数料なし", "日用品の金額は7円", "交際費の引落日は2月20日", "見込み入金を除くと", "2月16日に副業手取り3円", "カード払いを解除"} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), q, nil)
		if e != nil || len(r.Proposals) != 1 {
			t.Fatal(i, e, r.Text)
		}
		if i >= 1 && i <= 3 {
			if !strings.Contains(r.Text, "どの費目") || len(r.Funding) != 0 {
				t.Fatal(i, r.Text)
			}
			continue
		}
		if len(r.Funding) != 1 {
			t.Fatal(i, r.Text)
		}
		f := r.Funding[0]
		if i == 9 {
			if len(f.Moves) != 0 || f.TrialNet == nil || !f.ExcludeEstimatedIncome {
				t.Fatal(f)
			}
			continue
		}
		want := []Deferral{{"home", "2032-02-16", 8, 2}, {"social", "2032-02-17", 6, 1}}
		if i >= 4 {
			want[1].Fee = 0
		}
		if i >= 5 {
			want[0].Amount = 7
		}
		if i >= 6 {
			want[1].Payment = "2032-02-20"
		}
		if !reflect.DeepEqual(f.Moves, want) || i >= 7 && !f.ExcludeEstimatedIncome || i == 8 && f.TrialNet == nil {
			t.Fatal(i, r.Text, f.Moves)
		}
	}
}

func TestAddRemoveCard(t *testing.T) {
	for _, remove := range []string{"日用品", "交際費"} {
		var th Thread
		s := groupFixture()
		_, e := th.Discuss(t.Context(), s, 0, "相談", cardSteps(t, cardStepProposal, cardStepInput, cardNote))
		if e != nil {
			t.Fatal(e)
		}
		for i, q := range []string{"追加で交際費のうち6円を2月17日のカード引落に回すと", "追加で交際費のうち4円を2月18日のカード引落に回すと", remove + "のカード払いを解除"} {
			r, e := th.Discuss(t.Context(), s, uint64(i+1), q, nil)
			if e != nil {
				t.Fatal(e)
			}
			if i == 1 {
				if len(r.Funding) != 0 || !strings.Contains(r.Text, "すでに指定") {
					t.Fatal(r.Text)
				}
				continue
			}
			wantCount := 2
			if i == 2 {
				wantCount = 1
			}
			if len(r.Funding) != 1 || !r.Funding[0].ExcludeEstimatedIncome || len(r.Funding[0].Moves) != wantCount {
				t.Fatal(i, r.Text)
			}
			if i == 2 && r.Funding[0].MoveCategories[r.Funding[0].Moves[0].BudgetID] == remove {
				t.Fatal(r.Text)
			}
		}
	}
}

func TestIncompleteGroupStopsAllMoves(t *testing.T) {
	var th Thread
	s := groupFixture()
	missing := strings.Replace(groupStep, `"Amount":6`, `"Amount":16`, 1)
	r, e := th.Discuss(t.Context(), s, 0, "二つの費目", cardSteps(t, cardStepProposal, missing))
	if e != nil || len(r.Funding) != 0 || !strings.Contains(r.Text, "交際費") || !strings.Contains(r.Text, "1〜15円") {
		t.Fatal(e, r.Text)
	}
	r, e = th.Discuss(t.Context(), s, 1, "交際費の金額は5円", nil)
	if e != nil || len(r.Funding) != 1 || len(r.Funding[0].Moves) != 2 || r.Funding[0].Moves[1].Amount != 5 || r.Funding[0].Moves[0].Amount != 8 {
		t.Fatal(e, r.Text)
	}
}
