package application

import (
	"errors"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/forecast"
	"github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"
)

func TestFundingPreviewOrder(t *testing.T) {
	const day = "2032-02-15"
	n := int64(13)
	event := forecast.Event{ID: "fact/job", Date: day, Yen: &n}
	base := []forecast.Event{event}
	q := FundingInputs{
		Window:    domain.Window{Start: "2032-02-01", End: "2032-02-29"},
		Entries:   []domain.Entry{{Fact: domain.Fact{ID: "job", Date: day, Yen: &n, Confidence: "estimated"}}},
		Available: day, Trial: &n,
	}
	held, err := q.Preview(base)
	if err != nil || held.Held == nil || held.Trial != nil || len(held.Events) != 1 {
		t.Fatal(held, err)
	}
	q.Exclude = true
	trial, err := q.Preview(base)
	if err != nil || trial.Excluded != 1 || trial.Held != nil || trial.Trial == nil || len(trial.Events) != 2 || trial.Events[0].Yen != nil || trial.Events[1].ID != "trial/net" {
		t.Fatal(trial, err)
	}
	q.Distinct = true
	if _, err = q.Preview(base); !errors.Is(err, domain.ErrChange) {
		t.Fatal(err)
	}
	q.Distinct = false
	q.Exclude = false
	q.Delays = []domain.IncomeDelay{{FactID: "job", Date: "2032-02-18"}}
	delayed, err := q.Preview(base)
	if err != nil || delayed.Events[0].Date != "2032-02-18" || delayed.Held == nil || delayed.Trial != nil {
		t.Fatal(delayed, err)
	}
	q.Available = "2032-02-18"
	if next, e := q.Preview(base); e != nil || next.Held == nil {
		t.Fatal(next, e)
	}
	q.Available = "2032-02-19"
	if next, e := q.Preview(base); e != nil || next.Trial == nil || next.Held != nil {
		t.Fatal(next, e)
	}
	if base[0] != event || len(base) != 1 {
		t.Fatal("試算条件が元の予定に混入")
	}
}
