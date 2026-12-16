package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestCardShiftPreview(t *testing.T) {
	s := fundingFixture()
	s.Opening = 0
	original := clone(s)
	var th Thread
	start, e := th.Discuss(t.Context(), s, 0, "変更", homeProposal)
	if e != nil {
		t.Fatal(e)
	}
	for i, tc := range []struct {
		q                    string
		before, after, early int64
	}{
		{"この案で見込み入金を除いて、副業の最短入金日は2月15日", 25, 15, 10},
		{"この案で日用品のうち８円を２月１６日のカード引落に回すと、手数料2円", 15, 17, 2},
		{"見込み入金を含めると？", 10, 11, 2},
		{"副業の最短入金日は3月16日", 10, 11, 11},
		{"カード払いをやめると？", 20, 10, 10},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(start.Proposals, r.Proposals) {
			t.Fatal(i, r.Text, e)
		}
		f := r.Funding[0]
		if f.Current.Total != tc.before || f.Proposed.Total != tc.after || f.Proposed.BeforeAvailable != tc.early {
			t.Fatal(i, r.Text, f.Current.Total, f.Proposed.Total, f.Proposed.BeforeAvailable)
		}
		var increase *FundingIncrease
		switch i {
		case 1:
			increase = &FundingIncrease{Date: "2032-02-16", Current: 10, Proposed: 12, Extra: 2}
		case 2, 3:
			increase = &FundingIncrease{Date: "2032-03-15", Current: 10, Proposed: 11, Extra: 1}
		}
		if !reflect.DeepEqual(f.FirstIncrease, increase) {
			t.Fatal(i, f.FirstIncrease, increase)
		}
		if i >= 1 && i <= 3 {
			if len(f.Moves) != 1 || f.Proposed.Periods[0].Closing != -2 || !strings.Contains(r.Text, "引落は登録されません") {
				t.Fatal(i, r.Text)
			}
		} else if len(f.Moves) != 0 {
			t.Fatal(i)
		}
	}
	if !reflect.DeepEqual(s, original) {
		t.Fatal("snapshot changed")
	}
}
func TestCardShiftRejectsInvalid(t *testing.T) {
	for _, q := range []string{"日用品11円を2月16日", "日用品0円を2月16日", "日用品5円を2月13日", "日用品5円を3月18日", "食費5円を2月16日", "日用品5円を2月30日", "日用品5円を2月17日"} {
		s := fundingFixture()
		if strings.HasSuffix(q, "17日") {
			b := s.Budgets[0]
			b.ID = "other"
			s.Budgets = append(s.Budgets, b)
		}
		var th Thread
		if _, e := th.Discuss(t.Context(), s, 0, "変更", homeProposal); e != nil {
			t.Fatal(e)
		}
		r, e := th.Discuss(t.Context(), s, 1, "この案で"+q+"のカード引落にしたら？", nil)
		if e != nil || len(r.Funding) != 0 || len(r.Proposals) != 1 || !strings.Contains(r.Text, "試算は行っていません") {
			t.Fatal(q, r.Text, e)
		}
	}
}
