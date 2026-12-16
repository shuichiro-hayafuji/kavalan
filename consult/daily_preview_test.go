package consult

import (
	"context"
	"math"
	"reflect"
	"testing"
)

func TestDailyPreviewBounds(t *testing.T) {
	s := fixture()
	s.ForecastStart = "2032-02-15"
	s.BalanceSource = "試験"
	s.AsOf = s.ForecastStart + "T00:00:00+09:00"
	s.Facts = nil
	original := clone(s)
	for _, rate := range []int64{0, 3, 47} {
		p, err := s.dailyPreview(DailyPreview{s.Version, "f", yen(rate), ""})
		if err != nil || p.Result.Daily == nil {
			t.Fatal(err)
		}
		d := p.Result.Daily
		if d.Days != 2 || d.Start != s.ForecastStart || d.End != s.End || d.Spent != 5 || d.Limit != 5+rate*2 || *p.Input.Changes[0].Limit != d.Limit || !reflect.DeepEqual(s, original) {
			t.Fatal(d)
		}
	}
	for _, bad := range []DailyPreview{{"v1", "f", nil, ""}, {"v1", "f", yen(-1), ""}, {"v1", "f", yen(math.MaxInt64), ""}, {"v1", "s", yen(1), ""}, {"v1", "missing", yen(1), ""}, {"v1", "u", yen(1), ""}} {
		if _, err := s.dailyPreview(bad); err != ErrChange {
			t.Fatal(err, bad)
		}
	}
	if _, err := s.dailyPreview(DailyPreview{"old", "f", yen(5), ""}); err != ErrStale {
		t.Fatal(err)
	}
	if _, err := parseStep(`{"DailyPreview":{"Version":"v1","BudgetID":"f","Yen":3},"Answer":"conflict"}`); err != ErrStep {
		t.Fatal(err)
	}
}

func TestDailyPreviewDoesNotTrustModelTotals(t *testing.T) {
	s := fixture()
	result, e := s.Discuss(t.Context(), "日割り", func(_ context.Context, turn Turn) (string, error) {
		if len(turn.History) == 0 {
			return `{"DailyPreview":{"Version":"v1","BudgetID":"f","Yen":4}}`, nil
		}
		return `{"Answer":"月額9999円"}`, nil
	})
	if e != nil || len(result.Proposals) != 1 || result.Proposals[0].Result.Daily.Limit != 21 || result.Proposals[0].Result.Differences[0].After != 21 {
		t.Fatal(e)
	}
}

func TestDailyOffsetTiming(t *testing.T) {
	for _, tt := range []struct {
		date                     string
		spent, before, cut, need int64
	}{
		{"2032-02-13", 0, 0, 12, 10},
		{"2032-02-14", 0, 0, 12, 10},
		{"2032-02-15", 0, 10, 11, 10},
		{"2032-02-15", 11, 10, 0, 10},
		{"2032-02-13", 12, 0, 0, 10},
	} {
		s := fundingFixture()
		s.Budgets[0].Mode = "daily"
		s.Budgets[0].Payment = ""
		s.Budgets = append(s.Budgets, Budget{"social", "交際費", s.Start, "2032-02-14", 12, tt.spent, "dated", tt.date})
		original := clone(s)
		p, err := s.dailyPreview(DailyPreview{s.Version, "home", yen(10), "social"})
		if err != nil {
			t.Fatal(err)
		}
		o := p.Result.Daily.Offset
		if o == nil || o.BeforePayment != tt.before || o.Reduction != tt.cut || p.Result.Impact.Proposed.Total != tt.need || !reflect.DeepEqual(s, original) {
			t.Fatal(tt, o, p.Result.Impact)
		}
		// 1円ずつ減らして全候補を試し、最小の補填額を達成する最小の減額と照合する。
		for cut := int64(0); cut <= 12-tt.spent; cut++ {
			c, e := s.Compare([]Change{{"home", yen(23)}, {"social", yen(12 - cut)}})
			if e != nil || c.Impact.Proposed.Total < tt.need || (cut < tt.cut && c.Impact.Proposed.Total == tt.need) {
				t.Fatal(tt, cut, c.Impact, e)
			}
		}
	}
}

func TestDailyOffsetRejectsWrongPeriod(t *testing.T) {
	s := fundingFixture()
	s.Budgets = append(s.Budgets, Budget{"food", "食費", s.Start, "2032-02-14", 20, 0, "daily", ""})
	for _, id := range []string{"food", "unknown", "home"} {
		s.Budgets[0].End = "2032-02-15"
		if _, err := s.dailyPreview(DailyPreview{s.Version, "food", yen(5), id}); err != ErrChange {
			t.Fatal(id, err)
		}
	}
	s.Budgets[0].End = "2032-02-14"
	s.Budgets[0].Payment = "2032-03-18"
	if _, err := s.dailyPreview(DailyPreview{s.Version, "food", yen(5), "home"}); err != ErrChange {
		t.Fatal(err)
	}
}
