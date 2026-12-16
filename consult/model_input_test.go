package consult

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
)

func TestModelSummary(t *testing.T) {
	b, err := NewBook(fixture())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := b.StartThread()
	thread, _ := b.thread(id)
	next := func(turn Turn) {
		for _, exchange := range turn.History {
			var result Comparison
			if err := json.Unmarshal([]byte(exchange.Result), &result); err != nil {
				t.Fatal(err)
			}
			for _, report := range []Scenario{result.Current, result.Proposed, {Forecast: result.Required}} {
				days, periods := report.Forecast.Days, report.Forecast.Periods
				if len(days) == 0 || len(days) != len(periods) {
					t.Fatal("daily rows", len(days))
				}
				for i, d := range days {
					if d.Date != periods[i].End {
						t.Fatal(d.Date)
					}
				}
			}
			gaps := exchange.BudgetGapCounts
			if gaps == nil || gaps.Current < 0 || gaps.Proposed != nil && *gaps.Proposed < 0 {
				t.Fatal("shared counts")
			}
			gaps.Current = -1
			if gaps.Proposed != nil {
				*gaps.Proposed = -1
			}
		}
	}
	r, err := thread.Discuss(t.Context(), b.Snapshot(), 0, "2案を比較して", func(ctx context.Context, turn Turn) (string, error) { next(turn); return twoOptions(ctx, turn) })
	if err != nil || len(r.Proposals) != 2 {
		t.Fatal(err)
	}
	before := r.Proposals[0].Result.Proposed.Forecast
	if len(before.Days) <= len(before.Periods) {
		t.Fatal("display")
	}
	adopted, err := b.Adopt(Choice{id, r.Version, "summary", r.Revision, 1})
	if err != nil || !reflect.DeepEqual(before.Days, adopted.Current.Forecast.Days) {
		t.Fatal("adoption", err)
	}
}

func TestModelLimitBeforeSummary(t *testing.T) {
	var comparison Comparison
	comparison.Required.Days = make([]forecast.Day, 5000)
	if _, err := modelResult(comparison); err != ErrLimit {
		t.Fatal("size limit", err)
	}
}
