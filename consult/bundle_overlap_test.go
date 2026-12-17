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
		Parts: []MonthlyPart{{Category: "video", Amount: 5}, {Category: " Rent ", Amount: 2}},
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
	s.Facts = append(s.Facts, Fact{ID: "single", Category: "alias", Date: "2032-02-15", Yen: yen(-5), Confidence: "estimated"})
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

func TestBundleReuseExisting(t *testing.T) {
	p, q := privateDir(t), privateDir(t)
	b := openTest(t, p, q)
	existing := Series{ID: "video", Category: "original", Card: "A", First: "2032-01-14", PaymentDay: 15, Yen: -5, Every: 1}
	r, err := b.ReviewSchedule(ScheduleInput{Version: b.Snapshot().Version, Rules: []Series{existing}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{r.ID, r.Version, "existing"}); err != nil {
		t.Fatal(err)
	}
	before := b.Snapshot()
	input := MonthlyInput{before.Version, mediaSeries}
	result, err := before.Monthly(input)
	if err != nil {
		t.Fatal(err)
	}
	c := result.Candidates[0]
	req := MonthlyReview{MonthlyInput: input, Choices: []MonthlyChoice{{
		Key: c.Key, Category: c.Merchant, Choice: "continue", First: c.First, PaymentDay: 15, Amount: 7, Distinct: true,
		Parts: []MonthlyPart{{Category: "video", Amount: 5}, {Category: "music", Amount: 2}},
	}}}
	review, err := b.ReviewMonthly(req)
	if err != nil || review.Overlap == nil || len(review.Overlap.Options) != 1 {
		t.Fatal("options", err, review.Overlap)
	}
	link := review.Overlap.Options[0]
	req.OverlapToken = review.Overlap.Token
	for _, bad := range []map[string]string{{link.Part: "unknown"}, {"other": link.Rule}, {existing.ID: existing.ID}} {
		req.Reuse = bad
		if _, err = b.ReviewMonthly(req); err == nil {
			t.Fatal("invalid target", bad)
		}
	}
	req.Reuse = map[string]string{link.Part: link.Rule}
	preview, err := b.ReviewMonthly(req)
	if err != nil || preview.ID == "" || len(preview.Reused) != 1 || len(preview.Changes) != 1 || preview.After.Forecast.Days[2].Closing != preview.Before.Forecast.Days[2].Closing-2 || !reflect.DeepEqual(before, b.Snapshot()) {
		t.Fatal("preview", err)
	}
	token := ConfirmImport{preview.ID, preview.Version, "reuse"}
	if _, err = b.Import(token); err != nil {
		t.Fatal(err)
	}
	b = openTest(t, p, q)
	if _, err = b.Import(token); err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	if len(s.Schedule.Rules) != 2 || !reflect.DeepEqual(s.Schedule.Rules[0], existing) || len(s.Schedule.BundleLinks) != 1 || s.Schedule.BundleLinks[0] != link || len(s.Facts) != len(before.Facts)+1 {
		t.Fatal("restored")
	}
	input.Version = s.Version
	again, err := s.Monthly(input)
	if err != nil || len(again.Candidates[0].Matches) != 2 || again.Candidates[0].Previous != "continue" {
		t.Fatal("evidence", err)
	}
	s.Schedule.BundleLinks[0].Rule = "other"
	if b.Snapshot().Schedule.BundleLinks[0] != link {
		t.Fatal("mutable alias")
	}
}

func TestBundleReuseLimits(t *testing.T) {
	rule := Series{ID: "a", Category: "one", First: "2032-02-14", Every: 1, Yen: -5, Card: "A", MonthsLater: 1, PaymentDay: 15}
	for _, change := range []func(*Series){
		func(s *Series) { s.Last = s.First }, func(s *Series) { s.First = "2032-02-15" }, func(s *Series) { s.First = "2032-03-14" },
		func(s *Series) { s.Yen = -6 }, func(s *Series) { s.Every = 2 }, func(s *Series) { s.PaymentDay = 16 }, func(s *Series) { s.MonthsLater = 2 },
		func(s *Series) { s.Card = "B" }, func(s *Series) { s.Exceptions = map[string]Adjustment{"2032-03": {Skip: true}} },
	} {
		other := rule
		change(&other)
		if sameMonthlyPayment(rule, other) {
			t.Fatal(other)
		}
	}
	overlap := &BundleOverlap{Options: []BundleLink{{Part: "part1", Rule: "old", Label: "first"}, {Part: "part2", Rule: "old", Label: "second"}}}
	data := ScheduleData{}
	if _, err := data.reuseParts(map[string]string{"part1": "old", "part2": "old"}, overlap); err == nil {
		t.Fatal("duplicate target")
	}
}

func TestBundleSourceScope(t *testing.T) {
	p, q := privateDir(t), privateDir(t)
	b := openTest(t, p, q)
	history := func(src, shop string) MonthlyInput {
		return MonthlyInput{b.Snapshot().Version, historyHeader + src + ",a,2031-12-14," + shop + ",7\n" + src + ",b,2032-01-14," + shop + ",7\n"}
	}
	draft := func(in MonthlyInput) MonthlyReview {
		result, err := b.Snapshot().Monthly(in)
		if err != nil || len(result.Candidates) != 1 {
			t.Fatal("candidate", err)
		}
		c := result.Candidates[0]
		return MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{{Key: c.Key, Category: c.Merchant, First: c.First, Choice: "continue", Amount: 7, Distinct: true}}}
	}
	r, err := b.ReviewMonthly(draft(history("bank,A", "single")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Import(ConfirmImport{r.ID, r.Version, "source"}); err != nil {
		t.Fatal(err)
	}
	b = openTest(t, p, q)
	for _, src := range []string{"bank,A", "bank,B", "wallet,A"} {
		req := draft(history(src, "group"))
		req.Choices[0].Parts = []MonthlyPart{{Category: "alias", Amount: 7}, {Category: "new", Amount: 2}}
		req.Choices[0].Amount = 9
		r, err := b.ReviewMonthly(req)
		if err != nil || r.Overlap == nil || (len(r.Overlap.Options) > 0) != (src == "bank,A") {
			t.Fatal(src, err, r.Overlap)
		}
	}
}

func TestBundleRequiresParentCheck(t *testing.T) {
	b := openTest(t, privateDir(t), privateDir(t))
	in := MonthlyInput{b.Snapshot().Version, strings.ReplaceAll(mediaSeries, "media", "rent")}
	result, err := b.Snapshot().Monthly(in)
	if err != nil || len(result.Candidates) != 1 || len(result.Candidates[0].Matches) == 0 {
		t.Fatal("合算額の一致候補", err)
	}
	c := result.Candidates[0]
	req := MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{{Key: c.Key, Category: c.Merchant, Choice: "continue", First: c.First, PaymentDay: 15, Amount: 7, Parts: []MonthlyPart{{Category: "a", Amount: 5}, {Category: "b", Amount: 2}}}}}
	if _, err = b.ReviewMonthly(req); err != ErrSchedule {
		t.Fatal("未確認の合算額", err)
	}
	req.Choices[0].Distinct = true
	r, err := b.ReviewMonthly(req)
	if err != nil || r.ID == "" {
		t.Fatal("確認済みの合算額", err)
	}
}
