package consult

import (
	"reflect"
	"testing"
)

func TestReviseCardFields(t *testing.T) {
	s := fundingFixture()
	original := clone(s)
	var th Thread
	first, e := th.Discuss(t.Context(), s, 0, "変更", homeProposal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = th.Discuss(t.Context(), s, 1, "この案で見込み入金を除いて、副業の最短入金日は2月15日", nil); e != nil {
		t.Fatal(e)
	}
	for i, tc := range []struct {
		q, prompt, payment, available string
		amount, fee                   int64
	}{
		{"この案で日用品のうち8円を2月16日のカード引落に回すと、手数料2円", "", "16", "15", 8, 2},
		{"カード払いを7円に変更", "", "16", "15", 7, 2},
		{"手数料だけ3円にして", "", "16", "15", 7, 3},
		{"引落日は2月17日", "", "17", "15", 7, 3},
		{"2月18日なら？", "date", "", "", 0, 0},
		{"カードの引落日", "", "18", "15", 7, 3},
		{"では2月19日？", "date", "", "", 0, 0},
		{"副業の最短入金日", "", "18", "19", 7, 3},
		{"５円なら？", "yen", "", "", 0, 0},
		{"カード払いの金額", "", "18", "19", 5, 3},
		{"2円", "yen", "", "", 0, 0},
		{"手数料", "", "18", "19", 5, 2},
		{"手数料なし", "", "18", "19", 5, 0},
		{"3円", "yen", "", "", 0, 0},
		{"変更しない", "", "18", "19", 5, 0},
		{"副業の最短入金日は2月20日", "", "18", "20", 5, 0},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i+2), tc.q, nil)
		if e != nil || !reflect.DeepEqual(first.Proposals, r.Proposals) || r.CardPrompt != tc.prompt || !r.LocalPreview {
			t.Fatal(i, e, r.Text, r.CardPrompt)
		}
		if tc.prompt != "" {
			if len(r.Funding) != 0 {
				t.Fatal(i, r.Text)
			}
			continue
		}
		if len(r.Funding) != 1 {
			t.Fatal(i, r.Text)
		}
		f := r.Funding[0]
		if !f.ExcludeEstimatedIncome || f.AvailableFrom != "2032-02-"+tc.available || !reflect.DeepEqual(f.Moves, []Deferral{{"home", "2032-02-" + tc.payment, tc.amount, tc.fee}}) || f.Proposed.Periods[2].Closing != f.Current.Periods[2].Closing-tc.fee {
			t.Fatal(i, r.Text)
		}
	}
	if !reflect.DeepEqual(s, original) {
		t.Fatal("mutated snapshot")
	}
}
func TestCardReviseCorrection(t *testing.T) {
	s := fundingFixture()
	var th Thread
	for i, q := range []string{"案", "この案で日用品のうち8円を翌月のカード引落に回すと", "3月5日", "金額を15円に変更", "7円", "引落日を2月17日に変更", "2月20日", "カード払いを解除"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, homeProposal)
		if e != nil || r.CardPrompt != "" {
			t.Fatal(i, e, r.Text)
		}
		if i == 0 || i == 1 || i == 3 {
			if len(r.Funding) > 0 {
				t.Fatal(i, r.Text)
			}
			continue
		}
		if len(r.Funding) != 1 {
			t.Fatal(i, r.Text)
		}
		f := r.Funding[0]
		if i == 7 {
			if len(f.Moves) > 0 {
				t.Fatal(i)
			}
			continue
		}
		if len(f.Moves) != 1 || i >= 4 && f.Moves[0].Amount != 7 || i == 6 && f.Moves[0].Payment != "2032-02-20" {
			t.Fatal(i, r.Text)
		}
	}
}

func TestPendingDatesInPromptOrder(t *testing.T) {
	s := fundingFixture()
	var th Thread
	for i, q := range []string{"案", "この案で日用品のうち8円をカード払いにしたら", "副業の最短入金日は2月31日", "2月15日", "2月17日"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, homeProposal)
		if e != nil || r.CardPrompt != "" || (i < 4 && len(r.Funding) > 0) {
			t.Fatal(i, e, r.Text)
		}
		if i == 4 && (len(r.Funding) != 1 || r.Funding[0].AvailableFrom != "2032-02-15" || len(r.Funding[0].Moves) != 1 || r.Funding[0].Moves[0].Payment != "2032-02-17") {
			t.Fatal(r.Text)
		}
	}
}
