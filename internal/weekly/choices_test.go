package weekly

import (
	"errors"
	"testing"

	"github.com/shuichiro-hayafuji/kavalan/consult"
	"github.com/shuichiro-hayafuji/kavalan/internal/dayplan"
	"github.com/shuichiro-hayafuji/kavalan/internal/msgraph"
	"github.com/shuichiro-hayafuji/kavalan/internal/weekly/application"
)

func TestWeekDecisionBasis(t *testing.T) {
	q, _, _ := msgraph.NewDemo()
	book := func(v string) *consult.Book {
		b, e := consult.NewBook(consult.Snapshot{Version: v, Start: "2032-03-01", End: "2032-03-31", Anchor: 1})
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	b := book("first")
	in := application.ChoiceInput{Input: dayplan.WeekInput{Start: "2032-03-22", Title: "散歩", Desired: 2, Minutes: 15, Free: 30}, Action: "skip", Reason: "今回だけ"}

	propose := func() {
		v, e := decisions(b, q).Evaluate(in, false)
		if e != nil || v.Advice.Suggested != 2 {
			t.Fatal(v, e)
		}
		in.Digest = v.Digest
	}
	propose()
	// 8a7364f で同じ条件の提案から取得した確認値。
	if in.Digest != "31879538e1afe87c6c7ecb79e8842ee4e594181f6dedbfe9cee926575a85b821" {
		t.Fatal(in.Digest)
	}
	if _, e := decisions(book("new"), q).Evaluate(in, true); !errors.Is(e, application.ErrChoiceChanged) {
		t.Fatal("household", e)
	}
	if _, e := q.SavePreferences(dayplan.Preferences{Rules: []dayplan.Preference{{Title: "散歩", Start: "2032-03-23", End: "2032-03-23", Mode: dayplan.Low}}}); e != nil {
		t.Fatal(e)
	}
	if _, e := decisions(b, q).Evaluate(in, true); !errors.Is(e, application.ErrChoiceChanged) {
		t.Fatal("preference", e)
	}
	propose()
	done := make(chan error, 2)
	for range 2 {
		go func() { _, e := decisions(b, q).Evaluate(in, true); done <- e }()
	}
	a, c := <-done, <-done
	if a != nil {
		a, c = c, a
	}
	if a != nil || c != application.ErrChoiceChanged {
		t.Fatal(a, c)
	}
	saved, e := q.Choices()
	if e != nil || len(saved.Records) != 1 || len(saved.Rules) != 0 {
		t.Fatal(saved, e)
	}
	if records, e := q.Reports(); e != nil || len(records) > 0 {
		t.Fatal(e, records)
	}
}
