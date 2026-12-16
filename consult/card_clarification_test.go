package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestCardClarification(t *testing.T) {
	for _, tc := range []struct{ q, need, skip, answer string }{
		{"この案で日用品のうち8円をカード払いにしたら？", "引落日", "金額", "2月16日"},
		{"この案で日用品を2月16日のカード引落に回すと？", "金額", "引落日", "８円"},
		{"この案で日用品のうち11円を2月16日のカード引落にしたら", "金額", "引落日", "金額は8円"},
		{"日用品のうち8円を2月30日のカード引落に回すと", "引落日", "金額", "引落日は2月16日"},
		{"この案で日用品の一部をカード払いにすると", "金額", "", "8円、引落日は2月16日"},
	} {
		t.Run(tc.q, func(t *testing.T) {
			s := fundingFixture()
			var th Thread
			initial, e := th.Discuss(t.Context(), s, 0, "案", homeProposal)
			if e != nil {
				t.Fatal(e)
			}
			_, e = th.Discuss(t.Context(), s, 1, "この案で見込み入金を除いて、副業の最短入金日は2月15日", nil)
			if e != nil {
				t.Fatal(e)
			}
			r, e := th.Discuss(t.Context(), s, 2, tc.q, nil)
			if e != nil || !r.LocalPreview || len(r.Funding) != 0 || !strings.Contains(r.Text, tc.need) || tc.skip != "" && strings.Contains(r.Text, tc.skip) {
				t.Fatal(e, r.Text)
			}
			r, e = th.Discuss(t.Context(), s, 3, tc.answer, nil)
			if e != nil || len(r.Funding) != 1 || !reflect.DeepEqual(initial.Proposals, r.Proposals) {
				t.Fatal(e, r.Text)
			}
			f := r.Funding[0]
			if f.AvailableFrom != "2032-02-15" || !f.ExcludeEstimatedIncome || !reflect.DeepEqual(f.Moves, []Deferral{{"home", "2032-02-16", 8, 0}}) {
				t.Fatal(r.Text)
			}
		})
	}
}
func TestCardClarificationSeparate(t *testing.T) {
	s := fundingFixture()
	var th Thread
	for i, q := range []string{"案", "日用品の一部を翌月のカード引落に回すと？", "手数料2円", "５円", "2月16日", "3月5日", "カード払いを解除"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, homeProposal)
		if e != nil || len(r.Proposals) != 1 {
			t.Fatal(i, e, r.Text)
		}
		switch i {
		case 1, 2, 3, 4:
			if len(r.Funding) > 0 || !strings.Contains(r.Text, "引落日") || strings.Contains(r.Text, "金額") != (i <= 2) {
				t.Fatal(i, r.Text)
			}
		case 5:
			if len(r.Funding) != 1 || !reflect.DeepEqual(r.Funding[0].Moves, []Deferral{{"home", "2032-03-05", 5, 2}}) {
				t.Fatal(r.Text)
			}
		case 6:
			if len(r.Funding) != 1 || len(r.Funding[0].Moves) != 0 {
				t.Fatal(r.Text)
			}
		}
	}
}
func TestCardClarificationChoice(t *testing.T) {
	s := fixture()
	var th Thread
	for i, q := range []string{"2案", "この案でsocialの一部をカード払いにしたら", "2案目", "1円、2月16日"} {
		r, e := th.Discuss(t.Context(), s, uint64(i), q, twoOptions)
		if e != nil || i < 3 && len(r.Funding) != 0 || i == 3 && (len(r.Funding) != 1 || len(r.Funding[0].Moves) != 1) {
			t.Fatal(i, e, r.Text)
		}
	}
}

func TestNextMonthBounds(t *testing.T) {
	b := Budget{Category: "日用品", Limit: 10, Mode: "dated", Payment: "2032-01-31"}
	c := cardShift{amount: 1, month: "2032-02"}
	if msg := c.clarify(b, b.Payment, "2032-03-15"); !strings.Contains(msg, "2032-02-01〜2032-02-29") {
		t.Fatal(msg)
	}
	b.Payment = "2032-02-29"
	if msg := c.clarify(b, "2032-01-31", "2032-03-15"); !strings.Contains(msg, "範囲がありません") {
		t.Fatal(msg)
	}
}
