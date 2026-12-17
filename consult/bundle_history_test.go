package consult

import (
	"reflect"
	"testing"
	"time"
)

func TestBundleHistoryChanges(t *testing.T) {
	s := fixture()
	s.Start, s.End = "2032-02-01", "2032-05-15"
	a := Series{ID: "monthly-x-part-1", Category: "new", First: "2032-02-14", Last: "2032-02-14", Card: "card", Every: 1, MonthsLater: 1, PaymentDay: 15, Yen: -5}
	b := Series{ID: "old", Category: "original", First: "2032-01-14", Last: "2032-04-14", Card: "card", Every: 1, MonthsLater: 1, PaymentDay: 15, Yen: -2, ByMonth: map[time.Month]int64{3: -9}}
	data := ScheduleData{Monthly: map[string]string{"x": "continue"}, Rules: []Series{a, b}, BundleLinks: []BundleLink{{Part: "monthly-x-part-2", Rule: "old"}},
		Origins: []BundleOrigin{{ID: "monthly-x", Name: "group", First: a.First, Amount: 7, Parts: []MonthlyPart{{Category: "first", Amount: 5}, {Category: "second", Amount: 2}}}},
		Bills:   []Bill{{Card: "card", Payment: "2032-04-20", Amount: 3, Included: map[string]int64{a.ID + "/2032-02": 3}, Confirmed: true}}}
	plan, e := s.scheduleFor(data)
	if e != nil {
		t.Fatal(e)
	}
	saved := data.clone()
	groups, e := s.bundleHistory(data, plan.Lines, []Series{b})
	if e != nil || len(groups) != 1 || len(groups[0].Months) != 4 {
		t.Fatal(groups, e)
	}
	group := groups[0]
	if group.Name != "group" || *group.Original != 7 || !group.Members[1].Reused || group.Members[1].Original != "second" || group.Members[1].Category != "original" || *group.Members[1].Registered != 2 {
		t.Fatal(group)
	}
	for i, total := range []int64{7, 9, 2, 0} {
		row := group.Months[i]
		if row.Total != total || row.Delta == nil || *row.Delta != total-7 {
			t.Fatal(row)
		}
	}
	first := group.Months[0].Lines[0]
	if first.Remaining != -2 || first.Payment != "2032-03-15" || len(first.Invoices) != 1 || first.Invoices[0] != (BundlePayment{Payment: "2032-04-20", Amount: 3, Confirmed: true}) {
		t.Fatal(first)
	}
	if !reflect.DeepEqual(saved, data) {
		t.Fatal("集計で予定を変更")
	}
	unrelated, e := s.bundleHistory(data, plan.Lines, []Series{{ID: "other"}})
	if e != nil || len(unrelated) > 0 {
		t.Fatal("対象外", e)
	}
	s.ForecastStart = "2032-04-01"
	later, e := s.bundleHistory(data, plan.Lines, nil)
	if e != nil || later[0].Months[0].Month != "2032-02" || later[0].Months[0].Delta != nil {
		t.Fatal("繰越", later, e)
	}
	data.Origins = nil
	legacy, e := s.bundleHistory(data, plan.Lines, nil)
	if e != nil || legacy[0].Original != nil || legacy[0].Months[0].Delta != nil {
		t.Fatal("過去の金額を推定しない", e)
	}
}

func TestBundleHistoryRestore(t *testing.T) {
	p, q := privateDir(t), privateDir(t)
	b := openTest(t, p, q)
	in := MonthlyInput{b.Snapshot().Version, mediaSeries}
	result, err := b.Snapshot().Monthly(in)
	if err != nil {
		t.Fatal(err)
	}
	c := result.Candidates[0]
	req := MonthlyReview{MonthlyInput: in, Choices: []MonthlyChoice{{Key: c.Key, Category: "group", Choice: "continue", First: c.First, PaymentDay: 15, Amount: 7, Parts: []MonthlyPart{{Category: "one", Amount: 5}, {Category: "two", Amount: 2}}}}}
	r, err := b.ReviewMonthly(req)
	if err != nil || len(r.Bundles) != 1 {
		t.Fatal(err)
	}
	req.Choices[0].Parts[0].Amount = 99
	if _, err = b.Import(ConfirmImport{r.ID, r.Version, "save"}); err != nil {
		t.Fatal(err)
	}
	b = openTest(t, p, q)
	s := b.Snapshot()
	s.Schedule.Origins[0].Parts[0].Amount = 88
	rule := s.Schedule.Rules[0]
	rule.Yen = -8
	preview, err := b.ReviewSchedule(ScheduleInput{Version: s.Version, Rules: []Series{rule}})
	if err != nil || len(preview.Bundles) != 1 {
		t.Fatal(err)
	}
	g := preview.Bundles[0]
	if *g.Members[0].Registered != 5 || *g.Months[0].Delta != 3 || g.Months[0].Total != 10 {
		t.Fatal(g)
	}
	b.Discard(preview.ID)
	if b.Snapshot().Schedule.Rules[0].Yen != -5 {
		t.Fatal("破棄後に変更が残った")
	}
}
