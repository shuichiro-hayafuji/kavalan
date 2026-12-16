package consult

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	weekly "github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

func TestWeekAgentRead(t *testing.T) {
	b := spendingBook(t)
	const question = "2032-02-13の週の振り返り"
	const read = `{"DayRead":{"Kind":"週の振り返り","Date":"2032-02-13"}}`
	count := 0
	a := agent{book: b, weekPlans: func() ([]dayplan.RecordedDay, error) { return nil, nil }, model: func(_ context.Context, turn Turn) (string, error) {
		count++
		if len(turn.DaySkills) != 1 || turn.DaySkills[0].Kind != "週の振り返り" || len(turn.Previous)+len(turn.History) > 0 || turn.ExpenseAvailable || turn.StopAvailable {
			t.Fatal(turn)
		}
		return read, nil
	}}
	th := Thread{}
	if _, e := th.Discuss(t.Context(), b.Snapshot(), 0, "別の質問", func(context.Context, Turn) (string, error) { return `{"Answer":"以前の相談"}`, nil }); e != nil {
		t.Fatal(e)
	}
	r, e := th.answer(t.Context(), b.Snapshot(), 1, question, a)
	if e != nil || count != 1 || len(r.Sources) != 1 || !strings.Contains(r.Text, "体重の記録はありません") || !strings.Contains(r.Text, "2032-02-09") || strings.Contains(th.previous[len(th.previous)-1], "2032-02") {
		t.Fatal(r, e)
	}
	for _, raw := range []string{
		`{"DayRead":{"Kind":"週の振り返り","Date":"2032-02-14"}}`,
		`{"DayRead":{"Kind":"体重","Date":"2032-02-13"}}`,
		`{"Query":{"Kind":"facts","Start":"2032-02-13","End":"2032-02-13"}}`,
		`{"Answer":"未登録"}`,
		`{"Preview":{"Version":"v1"}}`,
	} {
		a.model = func(context.Context, Turn) (string, error) { return raw, nil }
		if _, e := b.Snapshot().answer(t.Context(), question, a); e != ErrStep {
			t.Fatal(raw, e)
		}
	}
	a.model = func(context.Context, Turn) (string, error) { return read, nil }
	if _, e := b.Snapshot().answer(t.Context(), "2032-02-13の週の食事の内訳", a); e != ErrStep {
		t.Fatal(e)
	}
	a.weekPlans = func() ([]dayplan.RecordedDay, error) { return nil, errors.New("offline") }
	if _, e := b.Snapshot().answer(t.Context(), question, a); e != weekly.ErrUnavailable {
		t.Fatal(e)
	}
	a.weekPlans = func() ([]dayplan.RecordedDay, error) {
		_, e := b.SaveDay(DayChange{Date: "2032-02-13", OperationID: "sample", Grams: 60000})
		return nil, e
	}
	if _, e := b.Snapshot().answer(t.Context(), question, a); e != ErrStale {
		t.Fatal(e)
	}
}
