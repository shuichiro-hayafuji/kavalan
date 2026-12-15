package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestAvailabilityDate(t *testing.T) {
	s := Snapshot{Start: "2031-12-15", End: "2032-03-14"}
	for raw, want := range map[string]string{"12月15日": "2031-12-15", "1/1": "2032-01-01", "2032-02-29": "2032-02-29", "3月14日": "2032-03-14", "2月30日": "", "2031年1月1日": "", "03/15": "", "12月14日": "", "2031-13-01": ""} {
		if got := s.availableDay(raw); got != want {
			t.Fatal(raw, got)
		}
	}
	s.End = "2032-12-15"
	if s.availableDay("12月15日") != "" || s.availableDay("2032年12月15日") != "2032-12-15" {
		t.Fatal("ambiguous year")
	}
}

func TestAvailabilityFollowup(t *testing.T) {
	s := fundingFixture()
	before := clone(s)
	var th Thread
	initial, e := th.Discuss(t.Context(), s, 0, "変更", homeProposal)
	if e != nil {
		t.Fatal(e)
	}
	for i, tc := range []struct {
		q, day       string
		earlier, now int64
		exclude      bool
	}{
		{"この案で見込み入金を除いて、副業の最短入金日は２月１３日", "2032-02-13", 0, 0, true},
		{"2月14日なら？", "2032-02-14", 10, 0, true},
		{"3月15日", "2032-03-15", 10, 0, true},
		{"では3月16日だと？", "2032-03-16", 15, 5, true},
		{"見込み入金を含めると？", "2032-03-16", 10, 0, false},
		{"副業の最短入金日を2032-02-13に変更", "2032-02-13", 0, 0, false},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+1), tc.q, nil)
		if e != nil || len(r.Funding) != 1 || !r.LocalPreview || !reflect.DeepEqual(initial.Proposals, r.Proposals) {
			t.Fatal(i, r.Text, e)
		}
		f := r.Funding[0]
		if f.AvailableFrom != tc.day || f.ExcludeEstimatedIncome != tc.exclude || f.Current.BeforeAvailable != tc.earlier || f.Proposed.BeforeAvailable != tc.now {
			t.Fatal(tc.q, r.Text)
		}
		for _, p := range []FundingPlan{f.Current, f.Proposed} {
			var after int64
			for _, due := range p.Deadlines {
				if due.Date >= tc.day {
					after += due.Additional
				}
			}
			if after+p.BeforeAvailable != p.Total {
				t.Fatal(tc.q, p)
			}
		}
		if tc.exclude && tc.day == "2032-03-15" && !strings.Contains(r.Text, "最初の期限は2032-03-15") {
			t.Fatal(r.Text)
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("saved simulation")
	}
}
func TestAvailabilityInvalidAndCurrent(t *testing.T) {
	s := fundingFixture()
	for _, preview := range []bool{false, true} {
		var th Thread
		rev := uint64(0)
		if preview {
			if _, e := th.Discuss(t.Context(), s, 0, "予算", homeProposal); e != nil {
				t.Fatal(e)
			}
			rev++
		}
		for _, q := range []string{"副業の最短入金日は2月30日", "2032-03-18"} {
			r, e := th.Discuss(t.Context(), s, rev, q, nil)
			if e != nil || len(r.Funding) != 0 || !strings.Contains(r.Text, "年月日") || (len(r.Proposals) == 1) != preview {
				t.Fatal(r.Text, e)
			}
			rev++
		}
		r, e := th.Discuss(t.Context(), s, rev, "2032年2月15日", nil)
		if e != nil || len(r.Funding) != 1 || r.Funding[0].BudgetPreview != preview || r.Funding[0].Current.BeforeAvailable != 10 {
			t.Fatal(r.Text, e)
		}
	}
}
func TestAvailabilityChoice(t *testing.T) {
	s := fixture()
	var th Thread
	if _, e := th.Discuss(t.Context(), s, 0, "2案", twoOptions); e != nil {
		t.Fatal(e)
	}
	r, e := th.Discuss(t.Context(), s, 1, "副業の最短入金日は2月15日", nil)
	if e != nil || len(r.Funding) > 0 || len(r.Proposals) != 2 {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, "2案目", nil)
	if e != nil || len(r.Funding) != 1 || r.Funding[0].AvailableFrom != "2032-02-15" {
		t.Fatal(r.Text, e)
	}
}

func TestCurrentAvailabilityChangeIncome(t *testing.T) {
	s := fundingFixture()
	var th Thread
	for i, q := range []string{"副業の最短入金日は3月16日", "見込み入金をすべて除くと副業はいくら必要？", "見込み入金を含めて再計算"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, nil)
		if e != nil || len(r.Funding) != 1 || r.Funding[0].AvailableFrom != "2032-03-16" || r.Funding[0].ExcludeEstimatedIncome != (i == 1) || r.Funding[0].Proposed.Total != r.Funding[0].Proposed.BeforeAvailable {
			t.Fatal(q, r.Text, e)
		}
	}
}
