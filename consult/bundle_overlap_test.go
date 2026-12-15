package consult

import (
	"reflect"
	"strings"
	"testing"
)

func TestBundleOverlapRequiresCurrentDecision(t *testing.T) {
	b := openTest(t, privateDir(t), privateDir(t))
	s := b.Snapshot()
	r, err := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: []Series{
		{ID: "old", Category: "other", Card: "A", First: "2032-02-13", PaymentDay: 16, Yen: -5, Every: 1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{r.ID, r.Version, "existing"}); err != nil {
		t.Fatal(err)
	}
	s = b.Snapshot()
	in := MonthlyInput{s.Version, mediaSeries}
	result, err := s.Monthly(in)
	if err != nil {
		t.Fatal(err)
	}
	c := result.Candidates[0]
	if len(c.Matches) != 0 {
		t.Fatal("合算額だけでは一致しない")
	}
	req := MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{{
		Key: c.Key, Category: c.Merchant, Choice: "continue", First: c.First, PaymentDay: 15, Amount: 7, Distinct: true,
		Parts: []MonthlyPart{{"video", 5}, {" Rent ", 2}},
	}}}
	check := func() string {
		t.Helper()
		blocked, err := b.ReviewMonthly(req)
		if err != nil || blocked.ID != "" || blocked.Overlap == nil || blocked.Overlap.Token == "" || len(blocked.Overlap.Reasons) != 2 || !reflect.DeepEqual(b.Snapshot(), s) {
			t.Fatal("未確認の登録", err, blocked.Overlap)
		}
		got := strings.Join(blocked.Overlap.Reasons, " ")
		for _, want := range []string{"カードと金額が一致", "費目名が一致", "other", "rent", "2032-02-16"} {
			if !strings.Contains(got, want) {
				t.Fatal(got)
			}
		}
		return blocked.Overlap.Token
	}
	req.OverlapToken = check()
	req.Choices[0].PaymentDay = 16
	changed := check()
	if changed == req.OverlapToken {
		t.Fatal("日付変更後の再確認が必要")
	}
	req.OverlapToken = changed
	req.Choices[0].Amount = 8
	req.Choices[0].Parts[1].Amount = 3
	req.OverlapToken = check()
	preview, err := b.ReviewMonthly(req)
	if err != nil || preview.ID == "" || preview.Overlap != nil || !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("別払いの試算", err)
	}
	b.Discard(preview.ID)
	if !reflect.DeepEqual(b.Snapshot(), s) {
		t.Fatal("破棄後の変更")
	}
}

func TestBundleOverlapScopes(t *testing.T) {
	s := fixture()
	s.Facts = append(s.Facts, Fact{"single", "alias", "2032-02-15", yen(-5), "estimated"})
	input := ScheduleInput{bundles: map[string]string{"part": "group", "sibling": "group"}, Rules: []Series{{ID: "second"}}}
	line := func(id string) Allocation {
		return Allocation{Occurrence: Occurrence{Key: id + "/2032-02", Category: id, Use: "2032-02-15", Payment: "2032-02-15", Yen: -5}}
	}
	lines := []Allocation{line("part"), line("sibling"), line("second")}
	got, err := s.bundleOverlap(input, lines)
	if err != nil || got == nil || len(got.Reasons) != 4 {
		t.Fatal(got, err)
	}
	for _, v := range got.Reasons {
		if !strings.Contains(v, "引落日と金額が一致") {
			t.Fatal(v)
		}
	}
	s.Evidence = map[string]Evidence{"single": {Included: true}}
	if result, err := s.bundleOverlap(input, lines[:2]); err != nil || result != nil {
		t.Fatal("同じ請求内や反映済みの出金", result, err)
	}
}
