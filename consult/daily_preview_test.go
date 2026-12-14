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
		p, err := s.dailyPreview(DailyPreview{s.Version, "f", yen(rate)})
		if err != nil || p.Result.Daily == nil {
			t.Fatal(err)
		}
		d := p.Result.Daily
		if d.Days != 2 || d.Start != s.ForecastStart || d.End != s.End || d.Spent != 5 || d.Limit != 5+rate*2 || *p.Input.Changes[0].Limit != d.Limit || !reflect.DeepEqual(s, original) {
			t.Fatal(d)
		}
	}
	for _, bad := range []DailyPreview{{"v1", "f", nil}, {"v1", "f", yen(-1)}, {"v1", "f", yen(math.MaxInt64)}, {"v1", "s", yen(1)}, {"v1", "missing", yen(1)}, {"v1", "u", yen(1)}} {
		if _, err := s.dailyPreview(bad); err != ErrChange {
			t.Fatal(err, bad)
		}
	}
	if _, err := s.dailyPreview(DailyPreview{"old", "f", yen(5)}); err != ErrStale {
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
