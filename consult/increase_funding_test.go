package consult

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestIncreaseFunding(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 30, Facts: []Fact{{ID: "pay", Category: "入金", Date: "2032-03-20", Yen: yen(50), Confidence: "estimated"}, {ID: "later", Category: "後日", Date: "2032-03-21", Yen: yen(-900), Confidence: "confirmed"}, {ID: "later-in", Category: "入金", Date: "2032-03-23", Yen: yen(200), Confidence: "estimated"}}, Budgets: []Budget{{"food", "食費", "2032-03-15", "2032-04-14", 31, 0, "daily", ""}}}
	b, e := NewBook(s)
	if e != nil {
		t.Fatal(e)
	}
	rule := Series{ID: "fee", Category: "会費", First: "2032-03-20", Every: 1, Yen: -10, ByMonth: map[time.Month]int64{3: -100}}
	rev, e := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: []Series{rule}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Import(ConfirmImport{rev.ID, rev.Version, "seed"}); e != nil {
		t.Fatal(e)
	}
	s = b.Snapshot()
	old := clone(s)
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "次に増額する支出は？", nil)
	if e != nil || !slices.Contains(r.DraftChoices, increaseNeed) {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 1, increaseNeed, nil)
	if e != nil || len(r.Funding) != 1 || len(r.Proposals) > 0 || !r.LocalPreview {
		t.Fatal(r.Text, e)
	}
	if len(r.FactWindows) != 1 || len(r.FactWindows[0].Periods) != 1 || r.FactWindows[0].Periods[0] != r.FactWindows[0].FactPeriod || r.FactWindows[0].FactPeriod != (FactPeriod{Start: s.Start, End: rule.First, EstimatedIncome: 1, EstimatedExpense: 1}) {
		t.Fatal(r.FactWindows)
	}
	f := r.Funding[0]
	if f.Through != rule.First || f.ExcludedCount != 1 || f.Current.Total != 26 || f.Proposed.Total != 76 || len(f.Current.Deadlines) != 1 || f.Current.Deadlines[0].Date != rule.First || len(f.Current.DebitRisks) != 1 || f.Current.DebitRisks[0].Additional != 76 {
		t.Fatalf("%+v", f)
	}
	if !reflect.DeepEqual(old, s) {
		t.Fatal("試算で家計が変化")
	}
	s.Version = "new"
	if _, e = th.Discuss(t.Context(), s, 2, increaseNeed, nil); e != ErrStale {
		t.Fatal(e)
	}
}

func TestIncreaseFundingDates(t *testing.T) {
	s := increaseSample()
	var th Thread
	r, e := th.Discuss(t.Context(), s, 0, "変動を確認", cardSteps(t, `{"Query":{"Kind":"recurring_increase","Start":"2032-03-15","End":"2032-08-14"}}`, `{"Answer":"確認しました"}`))
	if e != nil || !slices.Contains(r.DraftChoices, increaseNeed) {
		t.Fatal(r.Text, e)
	}
	r, e = th.Discuss(t.Context(), s, 1, increaseNeed, nil)
	want := []string{}
	for _, d := range []string{"2032-04-12", "2032-04-15", "2032-05-12", "2032-08-03"} {
		want = append(want, increaseDateOption(d))
	}
	if e != nil || !slices.Equal(r.DraftChoices, want) || len(r.Funding) > 0 {
		t.Fatal(r.DraftChoices, e)
	}
	r, e = th.Discuss(t.Context(), s, 2, increaseDateOption("2032-05-15"), nil)
	if e != nil || !slices.Equal(r.DraftChoices, want) || len(r.Funding) > 0 {
		t.Fatal(r.DraftChoices, e)
	}
}

func TestIncreaseFundingGaps(t *testing.T) {
	s := increaseSample()
	s.Budgets = []Budget{{"food", "食費", s.Start, s.End, 500, 0, "daily", ""}, {"future", "日用品", "2032-04-15", s.End, 50, 0, "daily", ""}}
	r := Reply{Funding: []FundingResult{{Through: "2032-04-12"}}}
	s.checkChatBudgets(&r)
	if len(r.BudgetChecks) != 1 || !slices.Equal(r.BudgetChecks[0].Gaps, []BudgetGap{{"日用品", s.Start, "2032-04-12"}}) {
		t.Fatal(r.BudgetChecks)
	}
}

func TestIncreaseAvailability(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Opening: 0, Facts: []Fact{
		{ID: "fee1", Category: "会費", Date: "2032-03-16", Yen: yen(-5), Confidence: "confirmed"},
		{ID: "income", Category: "入金", Date: "2032-03-17", Yen: yen(10), Confidence: "estimated"},
		{ID: "fee2", Category: "会費", Date: "2032-03-20", Yen: yen(-30), Confidence: "confirmed"},
		{ID: "later", Category: "会費", Date: "2032-03-28", Yen: yen(-8), Confidence: "confirmed"},
		{ID: "future", Category: "後日", Date: "2032-04-01", Yen: yen(-900), Confidence: "confirmed"},
	}}
	days := &increaseDates{dates: []string{"2032-03-20", "2032-03-28"}}
	var th Thread
	th.increaseDays = days
	old := clone(s)
	for i, tc := range []struct {
		q, through, day        string
		before, without, total int64
	}{
		{"副業の最短入金日は３月２０日", "", "", 0, 0, 0},
		{increaseDateOption("2032-03-20"), "2032-03-20", "2032-03-20", 5, 5, 25},
		{"副業の最短入金日を4月15日に変更", "", "", 0, 0, 0},
		{"3月21日なら？", "2032-03-20", "2032-03-21", 25, 35, 25},
		{increaseDateOption("2032-03-28"), "2032-03-28", "2032-03-21", 25, 35, 33},
		{"副業の最短入金日は2032-03-15", "2032-03-28", "2032-03-15", 0, 0, 33},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i), tc.q, nil)
		if e != nil || !r.LocalPreview || len(r.Proposals) > 0 {
			t.Fatal(i, e, r.Text)
		}
		if tc.through == "" {
			if len(r.Funding) != 0 || i == 0 && len(r.DraftChoices) != 2 {
				t.Fatal(i, r)
			}
			continue
		}
		if len(r.Funding) != 1 {
			t.Fatal(i, r.Text)
		}
		f := r.Funding[0]
		if f.AvailableUntil != s.End || f.Through != tc.through || f.AvailableFrom != tc.day || f.Current.BeforeAvailable != tc.before || f.Proposed.BeforeAvailable != tc.without || f.Current.Total != tc.total || f.Proposed.Total != tc.total+10 || f.TrialNet != nil {
			t.Fatalf("%d %+v", i, f)
		}
	}
	if days.through != "" || days.available != "" || !reflect.DeepEqual(old, s) {
		t.Fatal("元の選択または家計を変更")
	}
}

func TestIncreaseTrial(t *testing.T) {
	s := Snapshot{Version: "v", Start: "2032-03-15", End: "2032-04-14", Anchor: 15, Facts: []Fact{
		{ID: "fee1", Category: "会費", Date: "2032-03-16", Yen: yen(-5), Confidence: "confirmed"},
		{ID: "income", Category: "入金", Date: "2032-03-17", Yen: yen(10), Confidence: "estimated"},
		{ID: "fee2", Category: "会費", Date: "2032-03-20", Yen: yen(-30), Confidence: "confirmed"},
		{ID: "future", Category: "後日", Date: "2032-04-01", Yen: yen(-900), Confidence: "confirmed"},
	}}
	before := clone(s)
	var th Thread
	th.increaseDays = &increaseDates{dates: []string{"2032-03-20"}}
	for i, tc := range []struct {
		q                         string
		current, without, early   int64
		held, distinct, candidate bool
	}{
		{"副業手取り10円", -1, 0, 0, false, false, false},
		{"3月17日", 25, 35, 5, true, false, false},
		{"別の収入として再試算", 15, 25, 5, false, true, true},
		{"3月20日なら？", 15, 25, 5, false, false, true},
		{"3月17日に副業手取り10円", 25, 35, 5, true, false, false},
		{"副業手取り３０円", 5, 5, 5, false, false, true},
		{"3月21日", 25, 35, 25, false, false, false},
		{"仮の副業入金を解除", 25, 35, 25, false, false, false},
		{"副業手取り0円", -1, 0, 0, false, false, false},
		{"4月31日に副業手取り30円", -1, 0, 0, false, false, false},
		{"2032-03-15", 0, 5, 0, false, false, true},
	} {
		r, e := th.Discuss(t.Context(), s, uint64(i), tc.q, nil)
		if e != nil || !r.LocalPreview || len(r.Proposals) > 0 {
			t.Fatal(i, e, r.Text)
		}
		if tc.current < 0 {
			if len(r.Funding) != 0 || r.TrialIncome != nil {
				t.Fatal(i, r.Text)
			}
			continue
		}
		if len(r.Funding) != 1 {
			t.Fatal(i, r.Text)
		}
		f := r.Funding[0]
		if f.Through != "2032-03-20" || f.Current.Total != tc.current || f.Proposed.Total != tc.without || f.Current.BeforeAvailable != tc.early || (f.HeldTrial != nil) != tc.held || f.DistinctTrial != tc.distinct || (r.TrialIncome != nil) != tc.candidate || f.ExcludedCount != 1 || tc.held && f.TrialNet != nil {
			t.Fatalf("%d %+v %v", i, f, r.TrialIncome)
		}
	}
	if !reflect.DeepEqual(before, s) {
		t.Fatal("仮入金で家計を更新")
	}
}
